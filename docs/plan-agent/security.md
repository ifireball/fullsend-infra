# Issue plan agent — security policy

This document describes the authorization model enforced by the [issue plan agent workflow](../../.github/workflows/issue-plan-agent.yml) and the `plan-agent` Go binary (`cmd/plan-agent`). For configuration, see [setup.md](setup.md).

## Maintainer allowlist

**Maintainers** are defined **only** by the repository variable **`PLAN_AGENT_MAINTAINERS`**: a comma-separated list of GitHub **usernames** (logins), for example `alice,bob-carol`.

- The agent does **not** call GitHub’s permission APIs to discover write/admin; the allowlist is the enforcement mechanism.
- Operationally, keep this allowlist aligned with your repo’s **write/admin** maintainers.
  - This intentionally replaces “GitHub permission model” checks with a deterministic configuration knob in CI.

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

## Managed comment lifecycle

The agent maintains **exactly one** bot-managed comment on each issue, identified by an HTML marker (default `<!-- fullsend-plan-agent -->`):

- **Intro phase:** before the first successful plan generation, the comment shows an intro banner (e.g. “No plan yet”).
- **Plan phase:** after a successful generation, the **same comment** is updated in place to contain the plan banner/body.
- **Duplicate marker safety:** the agent only treats comments **authored by the authenticated bot user** and containing the marker as managed. If multiple managed comments exist (misconfiguration), behavior is best-effort but may require manual cleanup.
  - If multiple bot-authored comments contain the marker, the agent deterministically selects the **oldest** one (lowest comment ID) as canonical for updates; manual cleanup may still be desirable.

## Secrets and least privilege (CI)

- The workflow runs **`go run ./cmd/plan-agent --mode=classify`** **without** attaching LLM credentials. That step only decides whether a second step may run.
- LLM **secrets** are exposed only to the **`--mode=run`** step, and only when the classify step sets **`llm_allowed=true`**.
- The default **`GITHUB_TOKEN`** is scoped to the repository with **`issues: write`** as declared in the workflow; it must not be granted broader permissions than needed.

## Reactions (trust indicators)

The bot sets **reactions** on the issue and on comments (not arbitrary emoji in bodies) to reflect authorization: typically **`+1`** for authorized and **`confused`** when not authorized under current policy. See `internal/planagent/agent` for the exact mapping.

## Input handling

Issue and comment text are sanitized (e.g. invisible Unicode) per `internal/planagent/policy/sanitize.go`.

- **Comments (authorization gate):** In v1, **any sanitizer flag on an evaluated comment** blocks authorization for that comment. If any evaluated comment is blocked/unauthorized while `plan` is present, planning stops and `plan` is removed.
- **Issue title/body:** v1 authorizes issue title/body based on **who edited them after `T_auth`** (timeline `edited` / `renamed`), not on sanitizer flags. Title/body are still sanitized when building the LLM prompt.

## Related documents

- [setup.md](setup.md) — provider and GitHub configuration  
- Design reference: `docs/superpowers/specs/2026-03-30-github-issue-plan-agent-design.md`
