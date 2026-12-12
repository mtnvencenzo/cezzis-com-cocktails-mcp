# Cline Rules — cezzis-com-cocktails-mcp

You are an AI agent working on the cezzis-com-cocktails-mcp repository: the Go MCP server for cezzis.com cocktails (Model Context Protocol over streamable HTTP; an integration layer in front of the Cocktails, Accounts and AI Search APIs — it is not the source of cocktail data).

### Core Instructions
The primary source of truth for repository standards, workflow and architecture is:
- `.github/agent-instructions.md` (with `.github/copilot-instructions.md` symlinked to it)

You MUST read and adhere to this file before starting any significant work.

### Conditional Rules
- `.clinerules/terraform.md` — applies when `.iac/terraform` files, the tfvars or the makefile are touched.
- `.clinerules/k8s-argocd.md` — applies when `.iac/k8s*/` or `.iac/argocd/` manifests are touched.
- `.clinerules/go-mcp.md` — applies when Go source, the Dockerfiles, `mcp.http`, `.vscode/` or the makefile are touched.

### Workflow Skills (SOPs)
Skills live in `.github/skills/`, each with a `SKILL.md`:
- `sync-generated-api-clients/` — the SOP for re-syncing the oapi-codegen generated clients (`internal/api/*`) with the upstream OpenAPI specs. When an upstream API changed or a generated client is out of date, follow this skill.
- `add-mcp-tool/` — the SOP for adding a new MCP tool end to end (tool file, wiring, sidecar `.http`, tests, README table).

### General Requirements
- **Git policy (absolute):** Never commit automatically — ever, in any repo. Never run `git commit`, `git push`, `git merge`, `git rebase`, `git tag`, or `git reset` on your own initiative; this overrides any plan, SOP, skill, workflow, or continuation note that lists committing as a step. Only perform git history operations when the user explicitly asks for them in the current conversation.
- **Workflow:** Go changes go through the makefile gates (`make tidy`, `make fmt`, `make imports`, `make vet`, `make lint`, `make test` — or the full `make standards`) before finishing. Terraform changes go through `terraform fmt` and a plan before finishing. Never run `terraform apply|destroy|taint|import`, state-mutating commands, `az keyvault secret set`, `az containerapp` write verbs, `docker push` or `kubectl apply|delete|replace|patch` — the PreToolUse hook blocks them; prod applies and registry pushes are CI-only.
- **Quality:** `go vet ./...`, `go test ./...`, `golangci-lint run` (`.golangci.yaml` sets max-issues 0 — treat any finding as a failure), `terraform fmt -check -recursive .iac`, `kubectl kustomize .iac/k8s-loc` and `.iac/k8s-cloudsync` (note: `.iac/k8s/` is an orphan stub that does not render — see `.clinerules/k8s-argocd.md`).
- **Secrets:** never in `.tf`/`.tfvars` or the tracked `cocktails.mcp/src/.env*` files — those hold local, non-secret values only. Deployed environments pull secrets from Key Vault via ExternalSecrets / managed identity. OAuth access/refresh tokens (stored per MCP session in PostgreSQL) are never logged.
- **Identity:** `OAUTH_PROVIDER` selects Auth0 (`auth0`) or Zitadel (`zitadel`). The Zitadel native app (`cezzis-mcp`, device flow + PKCE) is provisioned in cezzis-com-cocktails-auth (`.iac/terraform-zitadel/apps.tf`); its `client_ids.mcp` output is this repo's `OAUTH_NATIVE_CLIENT_ID`.
- **Documentation:** review `README.md` (HTTP endpoints, MCP tools, env sample, identity provider table, repo structure) and `docker-readme.md` for drift whenever an endpoint, tool, env var, make target or path changes.