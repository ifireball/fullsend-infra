# GitHub issue plan agent — design

## Purpose
Add a GitHub Actions workflow that uses the repository’s **`ubi-claude-dev`** container (from `Containerfile`) to generate and maintain an **implementation plan** for issues labeled `plan`, with a strict **security and authorization model**. Planning logic lives primarily in **Go** (`cmd/plan-agent` or equivalent). The workflow supports **Anthropic (Claude)** and **Gemini via Google Vertex AI**, with separate secret/setup documentation.


## Goals

- When a **maintainer** adds the `plan` label, evaluate whether the issue thread is **fully authorized**; if yes, run the headless LLM in the container and **update one bot comment** with the plan.
- **Never** invoke the LLM if **any** **unauthorized** content exists on the issue (per policy below). In that case **remove the `plan` label** and explain in the bot comment so maintainers know planning is off until they re-add `plan` after review.
- Reflect **trust state** using **GitHub reactions** (not arbitrary emoji in comment bodies) on the **issue** and on **each issue comment**.
- **One** bot-managed comment per issue: **intro** until the first successful planning run after a maintainer adds `plan`, then **the same comment** is **replaced in place** with plan content for all later updates.
- **Sanitize** inputs (e.g. strip invisible Unicode) and **flag** obviously problematic content; document behavior when flags fire.
- **Document** the security policy and **how to configure** secrets for each LLM backend.

## Non-goals

- Planning on **pull requests** or **fork workflows** unless explicitly added later.
- Editing or rewriting **user** comments; trust indicators are **reactions** only.
- Guaranteeing perfect detection of issue-body edits without using GitHub **timeline/events** (implementation must use appropriate APIs).
- **`workflow_dispatch`** and other manual refresh triggers are **out of scope** for v1 unless added later (maintainers re-add **`plan`** or use **Re-run workflow** after fixing ops errors).

---

## Security policy

### Roles

- **Maintainer:** any user with **write** or **admin** on the repository (GitHub collaborator permission model).
- **Non-maintainer:** everyone else, **including the issue author** when they are not a maintainer. Non-maintainer authors are **not** trusted for planning authorization beyond the rules below.

### Authorization timestamp `T_auth`

Define **`T_auth`** as the `created_at` time of the **most recent** `issues.labeled` event where:

- the label name is **`plan`**, and  
- the **actor** has **write** or **admin** on the repository, and  
- the **actor is a human user**, not a **bot** account: in the GitHub API, the actor’s **`type`** must be **`User`** (exclude **`Bot`**, e.g. `github-actions[bot]`, GitHub Apps, or other integrations).

**Rationale:** Service accounts and the default `GITHUB_TOKEN` can hold `issues: write` without representing a **maintainer’s** review. Only a **User** with write/admin establishes **`T_auth`**. If a **Bot** adds **`plan`**, treat it like **non-maintainer** labeling: **remove `plan`** immediately and update the bot comment / reactions.

This timestamp is the **trust boundary** for “what the maintainer last authorized.”

When loading label/timeline history, **paginate to completion** (or use an API that returns the authoritative latest event) so the **most recent** qualifying `plan` label by a **User** maintainer is not missed on high-traffic issues.

### What may be fed to the LLM

The LLM runs **only** when **every** in-scope part of the thread is **authorized** under **`T_auth`**:

- **Issue (title + body):** Authorized only if **no non-maintainer** has **edited title or body after `T_auth`**, as determined from **issue timeline / events** (not `issue.updated_at` alone, which changes on any activity).
- **Comments (evaluation set):** Consider **every** issue comment **except** the **plan-agent-managed** comment (identified by the hidden marker). That managed comment is **excluded** from authorization checks: it is **our** output and is **PATCHed** after every run, so it would **always** appear “updated after `T_auth`” under naive rules. It **must not** be treated as untrusted third-party content. When **building the LLM prompt**, either **omit** this comment or include only a **sanitized prior plan body** as optional context (implementation choice); do not treat it as user-supplied thread input.
- **Comments (rules):**  
  - **Maintainer-authored** (`User` with write/admin): treated as authorized for processing while policy allows a run (subject to sanitization).  
  - **Non-maintainer `User`:** authorized **only if** the comment’s **last update time** is **≤ `T_auth`**.  
  - **Other `Bot` accounts** (stale bots, release bots, etc., **not** the plan agent): apply the **same rule as non-maintainer users** — if **created or edited after `T_auth`**, the thread is **unauthorized** until a maintainer re-adds **`plan`** after review. **No allowlist in v1**; a future allowlist of bot logins may be added if operational pain warrants it.

If **any** item fails these checks, or is **flagged** by sanity rules (implementation defines “exclude from run” vs “block run”), the agent **must not** call the LLM, **must remove** the **`plan`** label, and **must** update the single bot comment and reactions accordingly.

### `plan` label

- If a **non-maintainer** adds **`plan`**, the workflow **removes** it immediately and updates the bot comment / reactions.
- If a **Bot** adds **`plan`** (same as non-maintainer for authorization purposes), **remove** it immediately (see **`T_auth`** above).
- If a **maintainer** adds **`plan`** but the thread is **not** fully authorized at evaluation time, **do not** run the LLM; **remove `plan`** and explain (maintainer can review and re-add `plan`).

### Maintainer re-adds `plan`

Re-adding **`plan`** after review establishes a **new `T_auth`**. Content that predates that moment may become authorized per the rules above; maintainers are expected to **review** before re-labeling.

---

## GitHub reactions (trust indicators)

Use the **Reactions API** on:

- the **issue** (for overall title/body authorization state), and  
- **each issue comment** (for that comment’s revision).

**Semantic mapping (documented for maintainers):**

| Reaction   | Meaning |
|------------|---------|
| **`+1`**   | **Authorized** under current **`T_auth`** for planning context. |
| **`confused`** | **Not authorized** — activity after **`T_auth`**, policy violation, or failed sanity / flagged content (per implementation). |

The bot **only manages its own reactions** on each object: before applying new state, **remove** the bot’s prior reactions on that issue/comment and **add** the correct one, so indicators stay consistent.

Optional third state: **`eyes`** on the issue only while waiting for a maintainer to add **`plan`** (intro phase). If this adds noise, omit and use **no** bot reaction until classified.

---

## Single bot comment lifecycle

- **Marker:** hidden HTML comment in the body (e.g. `<!-- fullsend-plan-agent -->`) for idempotent discovery. If **multiple** comments contain the marker (misconfiguration or race), **fail closed**: pick the **oldest** as canonical **or** report error and skip LLM until resolved (implementation must document the choice; **recommend oldest canonical** and remove duplicate markers in a follow-up maintainer action).
- **Phase 1 — intro:** Before the first successful plan generation after a maintainer **`plan`** add, the body is **intro** text: how a maintainer adds **`plan`**, and if unauthorized content already exists, say so clearly.
- **Phase 2 — plan:** After the **first** successful run (full thread authorized, LLM invoked), **PATCH the same comment** to hold the **plan** markdown. Subsequent plan updates **PATCH** this comment only.
- If the LLM **must not** run, **do not** replace intro with a fabricated “plan”; keep or update the **one** comment to the appropriate **banner** (see below).

---

## Banner states (in the one bot comment)

1. **No plan yet** — Intro: add **`plan`** to start; note unauthorized content if present.
2. **Plan up to date** — **`plan`** present, LLM has run, no unauthorized content since **`T_auth`**.
3. **Plan outdated — unauthorized content** — Untrusted changes present; **`plan`** removed; instruct maintainers to review and re-add **`plan`** after review (with security warning not to re-label blindly).
4. **Plan outdated — all trusted but no `plan`** — Thread is clean relative to policy but **`plan`** was removed (e.g. manually); re-add **`plan`** to refresh.

States **3** and **4** imply **no LLM run** until a maintainer adds **`plan`** again and the thread passes checks.

**Deriving banner 1 vs 4:** Use the **single** bot comment’s **phase** and **`plan`** presence. **Banner 1** applies when the comment body is still **intro** (plan phase never successfully completed). **Banner 4** applies when the comment body is already **plan** content (a successful run happened in the past) but **`plan`** is **absent** and the thread is **fully authorized** — i.e. no unauthorized items and no blocking flags.

---

## Errors, retries, and partial failure

Applies after **pre-LLM checks pass** (`plan` present, thread fully authorized):

- **GitHub API errors** (comments, reactions, labels): **do not** treat as untrusted content. **Do not** remove **`plan`** solely for transient API failure. **Retry** the failing step with bounded retries where appropriate; if still failing, set the bot comment to a clear **operational error** state (distinct from banner **3** / unauthorized) and **leave `plan`** so a maintainer can re-trigger (e.g. by re-running the workflow or toggling the label after the outage).
- **LLM errors** (timeout, rate limit, non-200, empty or nonsensical output): same as above — **keep `plan`**, update the bot comment with **failure** text; optional **workflow retry** at the job level. **Do not** conflate model failure with **unauthorized** content.
- **Invalid or empty model output:** treat as **LLM failure**, not success; do not PATCH the plan comment to bogus content; preserve intro vs plan phase rules (if first run fails, remain on **intro** with error text).

Unauthorized content **still** removes **`plan`** per the security policy; operational failures **do not**.

---

## GitHub Actions triggers and behavior

Subscribe at least to:

- **`issues`:** `opened`, `edited`, `labeled`, `unlabeled`
- **`issue_comment`:** `created`, `edited`  
  **`deleted`:** v1 may omit; if a deleted comment leaves **stale bot reactions**, document cleanup in a later phase. If v1 handles delete, recompute trust and reactions from remaining comments.

**Per delivery:**

1. Load issue, labels, timeline/events as needed, comments, and locate the bot comment by marker (create if missing for **intro** path on `opened` / first touch).
2. Compute **`T_auth`** from label history (or equivalent API).
3. Classify **issue** and **each comment**; set **reactions** per mapping.
4. If **any** unauthorized or flagged blocking content exists and **`plan`** is present → **remove `plan`**, **no LLM**, update banner to **3** (or appropriate).
5. If **`plan`** present and **all** authorized → run containerized LLM, **PATCH** plan comment, banner **2**.
6. If **`plan`** absent and thread clean / intro only → banner **1** or **4** as appropriate.
7. Use **`concurrency`** keyed by **`issue_number`** to avoid races.

**Permissions:** `issues: write` (labels, comments, reactions). Confirm reaction endpoints under the token type used.

---

## Implementation architecture

- **Go** binary (e.g. `cmd/plan-agent`) implements state machine, GitHub API calls, sanitization, prompt assembly, and **orchestration** of **`docker run`** against **`ubi-claude-dev`** built from `Containerfile`.
- **Workflow:** checkout, Go build/run (or `go run`), `docker build` for the image, pass secrets into the container only for the LLM invocation step.
- **YAML** stays minimal: triggers, permissions, env, single command.

### Input sanitization

- Normalize Unicode; strip **zero-width**, **format**, and **bidirectional override** characters and similar **invisible** content; enforce **per-field and total** size limits.
- **Flag** obvious abuse (e.g. bidi floods, extreme homoglyph density); document whether flagged items **block** a run (default: **block** and remove **`plan`**) or are redacted.
- If sanitization **modifies** text used for display vs model, document the behavior.

### LLM backends

- **Configuration:** e.g. `PLAN_AGENT_LLM=anthropic|vertex` (exact names in implementation).
- **Anthropic / Claude Code:** use existing container entrypoint patterns; secrets such as **`ANTHROPIC_API_KEY`**.
- **Vertex / Gemini:** project, region, model id, auth via **service account** (e.g. JSON in a GitHub secret and **`GOOGLE_APPLICATION_CREDENTIALS`**) or documented future **OIDC/WIF** path.

A **separate setup document** (repository doc, not necessarily this file) must include end-to-end “how to configure” steps on both sides:

- **Cloud/model-provider side:** required project/account setup, APIs to enable, IAM/service account creation, minimal permissions, model/region configuration, and how to obtain/rotate credentials.
- **GitHub side:** required repository secrets/variables, required `GITHUB_TOKEN` permissions for issues/comments/reactions, workflow configuration knobs (e.g. backend selection), and safe operational guidance (including that `plan` added by non-maintainers/bots is removed).

---

## Testing and verification

- **Dry-run** mode (optional): compose prompt and classification without calling the LLM.
- Manual matrix: maintainer adds `plan` on clean thread → plan; non-maintainer comment → label removed + reactions; maintainer re-adds after review → plan updates; non-maintainer adds `plan` → label stripped.

---

## Related repository artifacts

- **Container image:** `Containerfile` → `ubi-claude-dev:latest` (see `README.md` and `.github/workflows/container-tests.yml`).
- **Security/setup:** dedicated markdown under `docs/` linking from the workflow README.

---

## Approval

This document reflects the **approved** design from brainstorming (2026-03-30): reactions-based trust indicators, single comment intro→plan, no LLM when any unauthorized content exists, `plan` removed in those cases, Go-first agent, dual LLM backends, sanitization, and documented security policy.
