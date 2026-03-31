# GitHub Issue Plan Agent Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Add a GitHub Action + Go agent that generates/updates a single “plan” comment on issues, running Claude Code in the repo container (or Gemini via Vertex), with a strict authorization model enforced by the `plan` label and trust-state reactions.

**Architecture:** A Go CLI (`cmd/plan-agent`) reads the GitHub event payload, queries GitHub APIs to compute `T_auth` and classify issue/comments, updates one bot comment + reactions, and only invokes the LLM when the issue is fully authorized. The workflow builds `ubi-claude-dev` from `Containerfile` and runs the agent on issue events.

**Tech Stack:** Go 1.25, GitHub Actions, GitHub REST API, Docker build/run, Claude Code CLI (in container), optional Vertex AI (Gemini) via provider CLI/SDK.

---

## File structure (to create/modify)

**Create:**
- `cmd/plan-agent/main.go` — CLI entrypoint; parses env/event, runs agent, exits non-zero on operational errors.
- `internal/planagent/agent/agent.go` — orchestrator: load issue/thread, classify, decide state, update GitHub, invoke LLM.
- `internal/planagent/config/config.go` — config/env parsing, validation, defaults (backend selection, dry-run, repo/issue ids).
- `internal/planagent/github/client.go` — GitHub API wrapper (issues, labels, comments, reactions, timeline/events).
- `internal/planagent/policy/tauth.go` — compute `T_auth` from timeline; enforce `actor.type == User` + write/admin.
- `internal/planagent/policy/classify.go` — classify issue body/title + comments as authorized/unauthorized/flagged; excludes managed bot comment.
- `internal/planagent/policy/sanitize.go` — stripping invisible Unicode / bidi controls; size limits; flagging rules.
- `internal/planagent/policy/reactions.go` — mapping to `+1` vs `confused`, and “remove bot’s prior reactions then apply”.
- `internal/planagent/llm/runner.go` — interface + prompt assembly; “no model if unauthorized” is enforced in agent (not runner).
- `internal/planagent/llm/anthropic.go` — invoke `claude` headless inside container (via `docker run`) with prompt.
- `internal/planagent/llm/vertex.go` — invoke Gemini via Vertex (initially via `gcloud` or a minimal SDK, per implementation choice).
- `internal/planagent/docker/run.go` — helper to run commands in `ubi-claude-dev` with mounted workspace and env passthrough.
- `internal/planagent/text/plan_comment.md.tmpl` — template for the single bot comment banner + body.
- `internal/planagent/text/intro_comment.md.tmpl` — template for intro phase content (same managed comment, pre-first-plan).

**Create (tests):**
- `internal/planagent/policy/tauth_test.go`
- `internal/planagent/policy/classify_test.go`
- `internal/planagent/policy/sanitize_test.go`

**Create (docs):**
- `docs/plan-agent/security.md` — security policy (link from workflow and README).
- `docs/plan-agent/setup.md` — end-to-end configuration (cloud/model provider + GitHub side), per spec.

**Create (workflow):**
- `.github/workflows/issue-plan-agent.yml`

**Modify:**
- `README.md` — add short section linking to `docs/plan-agent/security.md` + `docs/plan-agent/setup.md` and describing how to use `plan`.

---

## Task 1: Add core policy types + sanitize utilities (pure Go, no GitHub)

**Files:**
- Create: `internal/planagent/policy/sanitize.go`
- Test: `internal/planagent/policy/sanitize_test.go`

- [ ] **Step 1: Write failing tests for sanitization**

```go
package policy

import "testing"

func TestSanitize_StripsZeroWidthAndBidiControls(t *testing.T) {
	in := "a\u200bb\u202Eevil\u202Cc"
	out, res := SanitizeText(in, SanitizeOptions{MaxRunes: 10_000})
	if out == in {
		t.Fatalf("expected sanitization to modify text")
	}
	if !res.Modified {
		t.Fatalf("expected Modified=true")
	}
	if len(res.Flags) == 0 {
		t.Fatalf("expected some flags/reasons")
	}
}
```

- [ ] **Step 2: Run tests to verify they fail**

Run: `go test ./... -run TestSanitize -v`  
Expected: FAIL (SanitizeText undefined)

- [ ] **Step 3: Implement minimal sanitizer**

Implement `SanitizeText(string, SanitizeOptions) (string, SanitizeResult)` that:
- removes Unicode categories used for invisible/format controls (explicitly include zero-width + bidi override codepoints)
- enforces `MaxRunes` truncation with `SanitizeResult.Truncated=true`
- sets `SanitizeResult.Modified` and `Flags` (slice of short reasons)

- [ ] **Step 4: Run tests to verify they pass**

Run: `go test ./... -run TestSanitize -v`  
Expected: PASS

- [ ] **Step 5: Commit**

```bash
git add internal/planagent/policy/sanitize.go internal/planagent/policy/sanitize_test.go
git commit -m "feat: add text sanitization primitives for plan agent"
```

---

## Task 2: Implement `T_auth` computation rules (unit-tested)

**Files:**
- Create: `internal/planagent/policy/tauth.go`
- Test: `internal/planagent/policy/tauth_test.go`

- [ ] **Step 1: Write failing tests for `T_auth` selection**

```go
package policy

import (
	"testing"
	"time"
)

func TestComputeTAuth_UsesMostRecentPlanLabeledByMaintainerUser(t *testing.T) {
	t1 := time.Date(2026, 3, 1, 0, 0, 0, 0, time.UTC)
	t2 := time.Date(2026, 3, 2, 0, 0, 0, 0, time.UTC)

	events := []LabeledEvent{
		{Label: "plan", CreatedAt: t1, ActorType: "Bot", ActorPermission: "admin"},
		{Label: "plan", CreatedAt: t2, ActorType: "User", ActorPermission: "write"},
	}
	got, ok := ComputeTAuth(events)
	if !ok {
		t.Fatalf("expected ok")
	}
	if !got.Equal(t2) {
		t.Fatalf("expected %v, got %v", t2, got)
	}
}
```

- [ ] **Step 2: Run tests to verify they fail**

Run: `go test ./... -run TestComputeTAuth -v`  
Expected: FAIL (types/functions undefined)

- [ ] **Step 3: Implement minimal `ComputeTAuth`**

Define:
- `type LabeledEvent struct { Label string; CreatedAt time.Time; ActorType string; ActorPermission string }`
- `ComputeTAuth(events []LabeledEvent) (time.Time, bool)` selecting the latest event where:
  - label is `plan`
  - actor type is `User`
  - permission is `write` or `admin`

- [ ] **Step 4: Run tests to verify they pass**

Run: `go test ./... -run TestComputeTAuth -v`  
Expected: PASS

- [ ] **Step 5: Commit**

```bash
git add internal/planagent/policy/tauth.go internal/planagent/policy/tauth_test.go
git commit -m "feat: add T_auth computation policy for plan label events"
```

---

## Task 3: Classify issue + comments for authorization (unit-tested)

**Files:**
- Create: `internal/planagent/policy/classify.go`
- Test: `internal/planagent/policy/classify_test.go`

- [ ] **Step 1: Write failing tests for comment classification**

```go
package policy

import (
	"testing"
	"time"
)

func TestClassifyComment_NonMaintainerAfterTAuth_IsUnauthorized(t *testing.T) {
	tauth := time.Date(2026, 3, 2, 0, 0, 0, 0, time.UTC)
	c := Comment{
		ID:         1,
		AuthorType: "User",
		IsMaintainer: false,
		UpdatedAt:  time.Date(2026, 3, 3, 0, 0, 0, 0, time.UTC),
		Body:       "hello",
	}
	res := ClassifyComment(tauth, 999, c) // 999 = managed comment id
	if res.Authorized {
		t.Fatalf("expected unauthorized")
	}
}

func TestClassifyComment_ManagedComment_IsExcluded(t *testing.T) {
	tauth := time.Date(2026, 3, 2, 0, 0, 0, 0, time.UTC)
	c := Comment{ID: 999, AuthorType: "Bot", UpdatedAt: time.Now(), Body: "managed"}
	res := ClassifyComment(tauth, 999, c)
	if !res.Excluded {
		t.Fatalf("expected excluded")
	}
}
```

- [ ] **Step 2: Run tests to verify they fail**

Run: `go test ./... -run TestClassifyComment -v`  
Expected: FAIL (types/functions undefined)

- [ ] **Step 3: Implement minimal classification types**

Implement:
- `Comment` (id, author type, maintainer bool, updatedAt, body)
- `ClassifyComment(tauth time.Time, managedCommentID int64, c Comment) CommentClassification`
- Treat non-maintainer `User` and any third-party `Bot` (not managed comment) as unauthorized if updatedAt > tauth.
- Run `SanitizeText` and if it produces blocking flags (initially: any flags) mark `Flagged=true` and `Authorized=false`.

- [ ] **Step 4: Run tests to verify they pass**

Run: `go test ./... -run TestClassifyComment -v`  
Expected: PASS

- [ ] **Step 5: Commit**

```bash
git add internal/planagent/policy/classify.go internal/planagent/policy/classify_test.go
git commit -m "feat: classify issue/comments for authorization and managed-comment exclusion"
```

---

## Task 4: Add GitHub client wrapper (minimal endpoints)

**Files:**
- Create: `internal/planagent/github/client.go`
- Test: `internal/planagent/github/client_test.go` (optional in v1; start with policy unit tests + manual workflow validation)

- [ ] **Step 1: Decide GitHub API library**

Option A (recommended): `github.com/google/go-github/vXX` for typed REST calls.  
Option B: raw `net/http` + minimal structs.

Pick A unless it complicates timeline/events.

- [ ] **Step 2: Add dependency**

Run: `go get github.com/google/go-github/v69 github.com/google/go-querystring/query`  
Expected: `go.mod` updated

- [ ] **Step 3: Implement `Client` with auth**

Support:
- get issue (title/body/labels)
- list issue comments (id, author login/type, updatedAt, body)
- list issue events/timeline needed to find labeled events and determine whether the **issue title/body was edited by a non-maintainer after `T_auth`**
- add/remove `plan` label
- create/find/patch managed bot comment by marker
- list + delete bot reactions on issue/comment; add reaction

- [ ] **Step 3a: Pin the GitHub APIs for timeline + pagination**

Implementation must be explicit and fully paginated:
- **Label events / `T_auth`:** Use a timeline/events API that includes label events with actor and timestamp. Prefer the REST **timeline** endpoint if available for issues, and paginate until complete (or until the latest qualifying event is found with guarantees).
- **Issue edited after `T_auth`:** Use the same timeline/events stream to find `edited` events affecting the issue body/title and check whether any such event after `T_auth` has an actor that is not a maintainer `User`.

If the chosen endpoint requires special `Accept` headers (preview APIs), set them in `Client` and document the header in code.

- [ ] **Step 4: Commit**

```bash
git add go.mod go.sum internal/planagent/github/client.go
git commit -m "feat: add GitHub API client for plan agent operations"
```

---

## Task 5: Implement managed comment rendering (intro + plan + banners)

**Files:**
- Create: `internal/planagent/text/intro_comment.md.tmpl`
- Create: `internal/planagent/text/plan_comment.md.tmpl`
- Create: `internal/planagent/text/render.go`
- Test: `internal/planagent/text/render_test.go`

- [ ] **Step 1: Write failing render tests**

Test that rendering includes:
- marker `<!-- fullsend-plan-agent -->`
- banner state headings for 1/2/3/4
- “do not re-add plan blindly” warning in state 3

- [ ] **Step 2: Implement render functions**

`RenderIntro(RenderContext) string` and `RenderPlan(RenderContext) string`

- [ ] **Step 2a: Add operational error rendering**

Add a distinct “operational error” banner section used when GitHub API or LLM calls fail (spec: must **not** be conflated with unauthorized-content banner 3). It must:
- state that planning is temporarily failing due to an error
- instruct maintainers they may re-run or retry later
- preserve intro vs plan phase (if first run fails, remain intro + error)

- [ ] **Step 3: Commit**

```bash
git add internal/planagent/text
git commit -m "feat: add managed comment templates for intro and plan banners"
```

---

## Task 6: LLM prompt builder + backends

**Files:**
- Create: `internal/planagent/llm/runner.go`
- Create: `internal/planagent/llm/anthropic.go`
- Create: `internal/planagent/llm/vertex.go`
- Create: `internal/planagent/docker/run.go`
- Test: `internal/planagent/llm/prompt_test.go`

- [ ] **Step 1: Prompt builder tests**

Verify it includes:
- issue title/body (sanitized)
- authorized comments only (per classification)
- explicit instruction to output markdown plan only

- [ ] **Step 2: Implement Anthropic runner**

Use `docker run --rm` of `ubi-claude-dev:latest` with:
- workspace mounted
- `ANTHROPIC_API_KEY` passed
- headless `claude` invocation (exact flags to be determined during implementation; keep runner interface stable)

- [ ] **Step 3: Implement Vertex runner**

Initial approach options:
- `gcloud` CLI inside container (if present) — likely not; may require adding tooling or calling Vertex via HTTP/SDK from Go on runner.
- Go SDK / REST calls from the agent (recommended): avoid adding `gcloud` to the container.

Implement the simplest secure approach that works in Actions; document it in `docs/plan-agent/setup.md`.

- [ ] **Step 4: Commit**

```bash
git add internal/planagent/llm internal/planagent/docker
git commit -m "feat: add LLM prompt builder and Anthropic/Vertex runners"
```

---

## Task 7: Agent orchestrator (decision logic + reactions + label handling)

**Files:**
- Create: `internal/planagent/agent/agent.go`
- Create: `internal/planagent/config/config.go`
- Create: `cmd/plan-agent/main.go`
- Test: `internal/planagent/agent/agent_test.go` (table-driven with fake GitHub client)

- [ ] **Step 1: Define interfaces for testability**

`GitHubClient` interface used by agent, with a fake in tests.

- [ ] **Step 2: Write failing tests for “never run model if any unauthorized”**

Cases:
- `plan` present + one unauthorized comment → agent removes label; does NOT call runner; updates comment to state 3; reactions set to `confused`.
- `plan` added by non-maintainer or Bot → label removed; no model.
- clean + `plan` present → runner called once; comment patched to plan; reactions `+1`.
- issue edited by non-maintainer after `T_auth` (from timeline) → label removed; no model; issue reaction `confused`.
- operational GitHub API error while patching comment or setting reactions → label unchanged; comment shows operational error banner; agent exits non-zero.
- operational LLM error (timeout/empty output) → label unchanged; comment shows operational error banner; agent exits non-zero.

- [ ] **Step 3: Implement orchestration**

Flow:
- parse event -> repo/issue
- ensure managed comment exists (intro if needed)
- compute `T_auth` (paginate)
- classify issue/comment set (exclude managed comment) including: “issue edited by non-maintainer after `T_auth`” using timeline/events
- apply reactions (issue + each comment)
- if unauthorized & `plan` present -> remove label, update comment state 3, exit success
- else if authorized & `plan` present -> run LLM, patch plan comment state 2
- else if `plan` absent -> state 1 (intro phase) or 4 (previous plan exists) based on comment phase

Ensure: operational errors do not remove label.

- [ ] **Step 4: Commit**

```bash
git add cmd/plan-agent internal/planagent/agent internal/planagent/config
git commit -m "feat: implement plan agent orchestration and policy enforcement"
```

---

## Task 8: GitHub Actions workflow

**Files:**
- Create: `.github/workflows/issue-plan-agent.yml`

- [ ] **Step 1: Write workflow with minimal permissions**

Trigger on:
- `issues` (opened, edited, labeled, unlabeled)
- `issue_comment` (created, edited)

Set:
- `permissions: issues: write`
- `concurrency: plan-agent-${{ github.event.issue.number || github.event.number }}`

Steps:
- checkout
- setup-go (1.25)
- `docker build -t ubi-claude-dev:latest -f Containerfile .`
- run `go run ./cmd/plan-agent` with env (backend selection). **Only pass LLM secrets** when invoking the LLM (or conditionally set secrets at the job/step level based on a pre-check mode; see below).

- [ ] **Step 2: Add a safety guard in workflow**

If event is label `plan` and actor is not a maintainer User, the agent will remove it; the workflow should still run, but should not require secrets.

- [ ] **Step 2a: Add a two-phase workflow to minimize secret exposure**

Implement as either:
- **Two steps:**\n
  1) `go run ./cmd/plan-agent --mode=classify` (no secrets) to compute whether an LLM run is allowed.\n
  2) `go run ./cmd/plan-agent --mode=run` (with secrets) only if step 1 outputs `LLM_ALLOWED=true`.\n
  Use `GITHUB_OUTPUT` to wire conditionals.\n
OR
- **Single step with lazy secret use:** keep secrets in the job env but the agent must never log them and must only touch them when authorized. (Prefer the **two-step** approach.)

- [ ] **Step 3: Commit**

```bash
git add .github/workflows/issue-plan-agent.yml
git commit -m "ci: add issue plan agent workflow"
```

---

## Task 9: Documentation (security + setup, end-to-end)

**Files:**
- Create: `docs/plan-agent/security.md`
- Create: `docs/plan-agent/setup.md`
- Modify: `README.md`

- [ ] **Step 1: Write `docs/plan-agent/security.md`**

Must include:
- maintainer definition (write/admin)
- `T_auth` definition (User only; bots excluded)
- authorized vs unauthorized content rules
- reaction meanings (`+1`, `confused`)
- single managed comment behavior
- “never run model if any unauthorized content”

- [ ] **Step 2: Write `docs/plan-agent/setup.md` (end-to-end)**

Must include (per spec):
- **Cloud/model-provider side**: Anthropic (how to obtain key), Vertex (project/region/model, APIs, IAM/service account, minimal permissions, credential rotation)
- **GitHub side**: secrets/vars to set, token permissions, backend selection env vars, operational guidance, and security notes about `plan` removal

- [ ] **Step 3: Update README**

Link to docs and explain `plan` workflow in 5–10 lines.

- [ ] **Step 4: Commit**

```bash
git add docs/plan-agent README.md
git commit -m "docs: add plan agent security policy and setup guide"
```

---

## Task 10: Verification

- [ ] **Step 1: Run unit tests**

Run: `go test ./... -v`  
Expected: PASS

- [ ] **Step 2: Run existing container tests**

Run: `go test -v -timeout 30m ./...`  
Expected: PASS (includes existing container tests)

- [ ] **Step 3: Manual workflow smoke test (repo maintainers)**

Create a test issue:
- add non-maintainer comment → ensure `plan` removed, reactions `confused`, bot comment state 3, no plan generation
- maintainer adds `plan` after review → plan generated, state 2, reactions `+1`

---

## Plan review loop

After saving this plan:

1. Dispatch plan-document-reviewer with:\n
   - **Plan:** `docs/superpowers/plans/2026-03-31-github-issue-plan-agent.md`\n
   - **Spec:** `docs/superpowers/specs/2026-03-30-github-issue-plan-agent-design.md`\n
2. If issues found, fix and re-dispatch (max 3 iterations).

