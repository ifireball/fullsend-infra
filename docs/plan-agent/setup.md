# Issue plan agent — setup

End-to-end configuration for the [issue plan agent workflow](../../.github/workflows/issue-plan-agent.yml): **cloud / model provider**, **GitHub Actions**, and **rotation**. Security rules are summarized in [security.md](security.md).

---

## 1. GitHub repository configuration

### 1.1 Enable the workflow

Ensure `.github/workflows/issue-plan-agent.yml` is on the default (or targeted) branch. The workflow listens to:

- **Issues:** `opened`, `edited`, `labeled`, `unlabeled`  
- **Issue comments:** `created`, `edited`

### 1.2 Required repository variable

| Name | Purpose |
|------|---------|
| **`PLAN_AGENT_MAINTAINERS`** | Comma-separated GitHub **logins** allowed to establish **`T_auth`** and to add **`plan`** without it being stripped as illegal. Example: `alice,bob-carol`. **Required** — the agent exits if unset. |

Set under **Settings → Secrets and variables → Actions → Variables** (repository or organization level, depending on your setup).

### 1.3 Optional repository variables

| Name | Default | Purpose |
|------|---------|---------|
| **`PLAN_AGENT_LLM_BACKEND`** | `anthropic` (empty also selects Anthropic) | `anthropic`, `claude`, `vertex`, or `gemini` |

Other optional environment variables (set on the **run** step in the workflow if you use them):

| Name | Purpose |
|------|---------|
| **`PLAN_AGENT_MANAGED_MARKER`** | Override HTML marker for the bot comment (default `<!-- fullsend-plan-agent -->`). |
| **`PLAN_AGENT_WORKSPACE`** | Workspace path for Anthropic Docker bind-mount (default `.`). |
| **`PLAN_AGENT_CLAUDE_ARGS`** | Extra arguments for the `claude` CLI inside the container (quoted shell-style string). |

### 1.4 GitHub token permissions

The workflow declares:

```yaml
permissions:
  contents: read
  issues: write
```

`issues: write` is required for labels, comments, and reactions. Do not widen permissions without review.

### 1.5 Secrets (model access)

Attach secrets only to the **second** job step (**Plan agent (run with LLM)**), matching the workflow pattern: the **classify** step must **not** receive LLM credentials.

**Anthropic path**

| Secret | Required when |
|--------|----------------|
| **`ANTHROPIC_API_KEY`** | `PLAN_AGENT_LLM_BACKEND` is unset, `anthropic`, or `claude` |

**Vertex / Gemini path**

| Secret | Required when |
|--------|----------------|
| **`GOOGLE_APPLICATION_CREDENTIALS`** | Not a secret name in GitHub — see §2.4: store **service account JSON** in a secret (e.g. `VERTEX_SA_JSON`) and write it to a file in the step, then set `GOOGLE_APPLICATION_CREDENTIALS` to that path. |

You may use repository secrets or (with caution) organization secrets scoped to this repo.

### 1.6 Workflow behavior summary

1. **Classify** — `go run ./cmd/plan-agent --mode=classify` decides whether an LLM call **would** be allowed for this event and writes **`llm_allowed=true|false`** to **`GITHUB_OUTPUT`**.
   - If `llm_allowed=true`, classify exits early (no LLM, no secrets) and does **not** refresh the managed comment/reactions in that pass.
   - If `llm_allowed=false`, classify may still update the managed comment and reactions (for example to show “No plan yet” or “Plan outdated — unauthorized content”).
2. **Run** — the **Plan agent (run with LLM)** step runs only if **`llm_allowed`** is true; `go run ./cmd/plan-agent --mode=run` re-evaluates policy and may call the configured LLM with secrets present.

**Security behavior:** If a **non-maintainer User** or any **Bot** adds `plan`, or if unauthorized content is detected while `plan` is present, the agent removes the `plan` label and updates the managed comment with a warning (see [security.md](security.md)).

---

## 2. Cloud / provider configuration

Pick **one** backend: **Anthropic** (default) or **Vertex AI (Gemini)**.

### 2.1 Anthropic (Claude)

**Provider side**

1. Create an Anthropic API key in the Anthropic console for your workspace.
2. Restrict usage with organization policies and key scoping where available.
3. Store the key as GitHub secret **`ANTHROPIC_API_KEY`** and map it in the run step (see workflow).

**How the agent uses it**

- The agent runs **`claude`** inside the **`ubi-claude-dev`** image (built from `Containerfile` in CI) via Docker, passing **`ANTHROPIC_API_KEY`** into the container for that invocation only.

**Minimal IAM**

- No cloud IAM; manage access at Anthropic (account/key) and GitHub (secret visibility).

### 2.2 Google Vertex AI (Gemini)

**Provider side**

1. **GCP project** — Select or create a project billed for Vertex AI.
2. **Enable APIs** — Enable **Vertex AI API** (`aiplatform.googleapis.com`) for that project.
3. **Region** — Choose a region supported by your model (e.g. `us-central1`). The agent calls the regional endpoint `https://{location}-aiplatform.googleapis.com/...`.
4. **Service account (minimal IAM)**  
   Create a dedicated service account, for example `plan-agent-vertex@PROJECT_ID.iam.gserviceaccount.com`.  
   Attach a **minimal** role that allows generating content with Vertex generative models, for example:
   - **`roles/aiplatform.user`** (Vertex AI User) — common default for application calls to Vertex AI.  
   Tighten further with custom roles if your org requires it; the agent uses the **`generateContent`** REST API for the configured publisher model.
5. **Key or future OIDC** — For GitHub Actions today, a **JSON key** is the straightforward approach: create a key for that service account, store the **entire JSON** as a GitHub secret (never commit it).  
   **Preferred long-term:** workload identity federation (OIDC) from GitHub Actions to GCP so no long-lived JSON keys are stored; the current Go code loads credentials from **`GOOGLE_APPLICATION_CREDENTIALS`** pointing at a file. To use WIF you would extend the workflow to mint federated credentials and write a short-lived credential file or adjust the runner to use the default credentials chain.

**Environment variables for Vertex (run step)**

| Variable | Required | Notes |
|----------|----------|--------|
| **`PLAN_AGENT_VERTEX_PROJECT`** | Yes | GCP project ID. |
| **`PLAN_AGENT_VERTEX_LOCATION`** | Yes | Region, e.g. `us-central1`. |
| **`PLAN_AGENT_VERTEX_MODEL`** | No | Default `gemini-2.0-flash`. |
| **`GOOGLE_APPLICATION_CREDENTIALS`** | Yes | Absolute path to the service account JSON file on the runner. |

### 2.3 Example: Vertex secret wiring in GitHub Actions

In the **run** step, after checkout, write the JSON secret to a file and export the path (adapt secret name and env as needed):

```yaml
- name: Plan agent (run with LLM)
  if: steps.classify.outputs.llm_allowed == 'true'
  env:
    GITHUB_TOKEN: ${{ secrets.GITHUB_TOKEN }}
    PLAN_AGENT_MAINTAINERS: ${{ vars.PLAN_AGENT_MAINTAINERS }}
    PLAN_AGENT_LLM_BACKEND: ${{ vars.PLAN_AGENT_LLM_BACKEND }}
    PLAN_AGENT_VERTEX_PROJECT: ${{ vars.PLAN_AGENT_VERTEX_PROJECT }}
    PLAN_AGENT_VERTEX_LOCATION: ${{ vars.PLAN_AGENT_VERTEX_LOCATION }}
    PLAN_AGENT_VERTEX_MODEL: ${{ vars.PLAN_AGENT_VERTEX_MODEL }}
    ANTHROPIC_API_KEY: ${{ secrets.ANTHROPIC_API_KEY }}
    VERTEX_SA_JSON: ${{ secrets.VERTEX_SA_JSON }}
  run: |
    printf '%s\n' "$VERTEX_SA_JSON" > "${RUNNER_TEMP}/vertex-sa.json"
    export GOOGLE_APPLICATION_CREDENTIALS="${RUNNER_TEMP}/vertex-sa.json"
    go run ./cmd/plan-agent --mode=run
```

Use a dedicated secret name (e.g. **`VERTEX_SA_JSON`**) and **repository variables** for project/location/model so they are not secrets. For **Anthropic-only** repos, omit Vertex vars and the JSON file; for **Vertex-only**, omit **`ANTHROPIC_API_KEY`** or leave it unset and set **`PLAN_AGENT_LLM_BACKEND=vertex`**.

**Security note:** GitHub masks configured secrets in logs; do not print the file contents. Clear **`VERTEX_SA_JSON`** from `env` when testing Anthropic-only so the secret is not loaded unnecessarily.

### 2.4 Choosing a backend

Set **`PLAN_AGENT_LLM_BACKEND`** to:

- **`anthropic`** or **`claude`** — Docker + **`ANTHROPIC_API_KEY`**.  
- **`vertex`** or **`gemini`** — REST call from the Go process using **`GOOGLE_APPLICATION_CREDENTIALS`** and **`PLAN_AGENT_VERTEX_*`**.

---

## 3. Rotation and operational hygiene

### 3.1 Anthropic API key

- Rotate keys on a schedule or on any suspected exposure.  
- In Anthropic console: create a new key → update **`ANTHROPIC_API_KEY`** in GitHub → revoke the old key → re-run a failed workflow if needed.

### 3.2 Vertex service account key

- JSON keys do not auto-expire; rotate by creating a new key, updating the GitHub secret, then deleting the old key from GCP IAM.  
- Prefer migrating to **WIF** to eliminate long-lived keys when you can update the workflow and credential loading.

### 3.3 Maintainer list

- When maintainers offboard, remove them from **`PLAN_AGENT_MAINTAINERS`** promptly so they no longer establish **`T_auth`** or count as trusted commenters.

### 3.4 Audit

- Review GitHub Actions logs for failed classify/run steps; avoid printing secrets (workflow already avoids passing LLM secrets to classify).  
- In GCP, enable audit logs for Vertex AI if your compliance baseline requires it.

---

## 4. Quick checklist

- [ ] **`PLAN_AGENT_MAINTAINERS`** variable set with correct logins.  
- [ ] **`PLAN_AGENT_LLM_BACKEND`** set (or default Anthropic).  
- [ ] **Anthropic:** **`ANTHROPIC_API_KEY`** secret on the **run** step only.  
- [ ] **Vertex:** APIs enabled, SA with minimal Vertex role, JSON in a secret, **`GOOGLE_APPLICATION_CREDENTIALS`** + **`PLAN_AGENT_VERTEX_PROJECT`** + **`PLAN_AGENT_VERTEX_LOCATION`** on the **run** step.  
- [ ] Workflow file present and **`issues` / `issue_comment`** triggers acceptable for the repo.  
- [ ] **`plan`** label exists in the repository (create it under Issues → Labels).

For what the agent does when **`plan`** is added or removed, see [security.md](security.md) and the top-level [README](../../README.md#issue-plan-agent).
