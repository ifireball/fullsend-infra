# Issue plan agent — security policy

This document describes the authorization model enforced by the [issue plan agent workflow](../../.github/workflows/issue-plan-agent.yml) and the `plan-agent` Go binary (`cmd/plan-agent`). For configuration, see [setup.md](setup.md).

## Maintainer allowlist

**Maintainers** are defined **only** by the repository variable **`PLAN_AGENT_MAINTAINERS`**: a comma-separated list of GitHub **usernames** (logins), for example `alice,bob-carol`. GitHub org/repo roles are **not** consulted by the agent; if a user is not listed, they are treated as a non-maintainer for every policy check below.

## Authorization time `T_auth`

**`T_auth`** is the `created_at` time of the **most recent** issue timeline event that:

- is a **`labeled`** event for the label **`plan`**, and  
- the **actor** is a **`User`** (not a **`Bot`**), and  
- the actor’s login appears in **`PLAN_AGENT_MAINTAINERS`**.

If no such event exists, there is no valid `T_auth` for planning while the **`plan`** label is present on the issue (the agent treats the thread accordingly; see implementation in `internal/planagent/agent`).

**Rationale:** Bots (including `github-actions[bot]`) can hold `issues: write` without representing a human maintainer’s review. Only an allowlisted **User** establishes a trust boundary.

## The `plan` label

- If a **non-allowlisted User** or any **Bot** is responsible for the **current** **`plan`** label state (last add of `plan` while the label is still on the issue), the agent treats that as **illegal**: it updates the managed comment, sets reactions, and **removes** **`plan`**. No LLM call is made.
- If **`plan`** is present and the thread is **not** fully authorized (see below), the agent **does not** call the LLM, **removes** **`plan`**, and explains via the managed comment. An allowlisted maintainer may **re-add** **`plan`** after review, which establishes a **new** **`T_auth`**.

## What may be fed to the model

The LLM runs **only** when **`plan`** is on the issue, the label was added legally, and **every** evaluated part of the thread is authorized under **`T_auth`**:

- **Issue title and body:** No **unauthorized edit** after **`T_auth`**. Unauthorized editors are **Bots** and **Users** not in **`PLAN_AGENT_MAINTAINERS`** (timeline `edited` / `renamed` events after **`T_auth`**).
- **Comments:** Every comment **except** the **plan-agent managed** comment (identified by the HTML marker, default `<!-- fullsend-plan-agent -->`) is evaluated. The managed comment is excluded from authorization checks because the bot updates it in place.
  - **Allowlisted maintainer (`User` in the list):** treated as authorized (subject to sanitization rules in code).
  - **Anyone else (`User` not in the list, or `Bot`):** authorized only if the comment was last updated **at or before** **`T_auth`**. If created or edited **after** **`T_auth`**, the thread is unauthorized until a maintainer re-adds **`plan`** after review.

If **any** check fails, the agent **must not** call the LLM and **removes** **`plan`** when it was present under an authorized scenario (see operational-error handling in code: transient GitHub/LLM failures do **not** imply untrusted content).

## Secrets and least privilege (CI)

- The workflow runs **`go run ./cmd/plan-agent --mode=classify`** **without** attaching LLM credentials. That step only decides whether a second step may run.
- LLM **secrets** are exposed only to the **`--mode=run`** step, and only when the classify step sets **`llm_allowed=true`**.
- The default **`GITHUB_TOKEN`** is scoped to the repository with **`issues: write`** as declared in the workflow; it must not be granted broader permissions than needed.

## Reactions (trust indicators)

The bot sets **reactions** on the issue and on comments (not arbitrary emoji in bodies) to reflect authorization: typically **`+1`** for authorized and **`confused`** when not authorized under current policy. See `internal/planagent/agent` and `internal/planagent/policy` for the exact mapping.

## Input handling

Issue and comment text are sanitized (e.g. invisible Unicode) and may be flagged per `internal/planagent/policy/sanitize.go`. Flagged or oversized content can block a run; details are defined in code and tests.

## Related documents

- [setup.md](setup.md) — provider and GitHub configuration  
- Design reference: `docs/superpowers/specs/2026-03-30-github-issue-plan-agent-design.md`
