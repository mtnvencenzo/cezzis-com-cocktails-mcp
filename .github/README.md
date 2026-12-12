# .github — AI-assistant configuration for cezzis-com-cocktails-mcp

This directory (plus its symlinks) is the single source of truth for the repo's AI-assistant setup. Everything here is tool-neutral Markdown or a small Node script; the tool-specific entry points are symlinks, so there is one copy of each file.

## Layout

| Path | What it is |
| --- | --- |
| `agent-instructions.md` | Canonical, tool-neutral agent instructions. `.github/copilot-instructions.md` is a symlink to it. |
| `skills/sync-generated-api-clients/` | SOP for re-syncing the oapi-codegen clients with the upstream OpenAPI specs. |
| `skills/add-mcp-tool/` | SOP for adding a new MCP tool end to end. |
| `hooks/scripts/policy_hook.mjs` | The one policy hook behind both Cline hook entry points. |
| `workflows/` | The CI pipeline (`cezzis-mcp-cicd.yaml`). Not AI config. |

## Cline entry points

| Path | Purpose |
| --- | --- |
| `.clinerules/00-core.md` | Always-on rules; `.cursorrules` is a symlink to it. |
| `.clinerules/terraform.md` | Conditional rule (paths: `.iac` Terraform + the tfvars + the makefile). |
| `.clinerules/k8s-argocd.md` | Conditional rule (paths: `.iac/k8s*/`, `.iac/argocd/`). |
| `.clinerules/go-mcp.md` | Conditional rule (paths: Go source, Dockerfiles, `mcp.http`, `.vscode/`, makefile). |
| `.clinerules/hooks/PreToolUse`, `.clinerules/hooks/PostToolUse` | Extension entry points (no extension, `$0`-based walk-up, marker `GitVersion.yml`). |
| `.cline/hooks/PreToolUse.sh`, `.cline/hooks/PostToolUse.sh` | CLI/SDK entry points; symlinks to the `.clinerules/hooks/` wrappers. |
| `.cline/skills`, `.cursor/skills` | Symlinks to `.github/skills/`. |

## Policy

- **PreToolUse blocks remote-state and secret mutations:** `terraform apply|destroy|taint|import` and state-mutating `terraform state` calls; `kubectl apply|delete|replace|patch`; `az keyvault secret set`; `az containerapp` write verbs; `docker push`; and git history mutations (`commit|push|pull|merge|rebase|...`, the never-commit policy). Read-only equivalents (`terraform plan|show|output`, `go test|vet|build`, `make standards|test|cover|compile`, `az ... show|get|list`, `kubectl get|logs|kustomize`) pass. The one-time ArgoCD applies and any local prod plan (Azure creds + backend init) are documented human steps (root `README.md`).
- **PostToolUse reminds** when Go source changed (makefile gates; golangci max-issues 0), a generated client changed (`internal/api/**` — never hand-edit, regenerate via `make gen-*`), `go.mod`/`go.sum` changed (`make tidy`; the `tool` directive), the makefile or a Dockerfile changed (CI contract; repo-root docker context; ports), Terraform files changed (fmt/validate/plan; state key `cocktails/prd-cocktails-mcp.tfstate`; prod modules currently commented out), k8s/ArgoCD manifests changed (render `k8s-loc`/`k8s-cloudsync`; `.iac/k8s` is an orphan stub; the image updater owns the tags), config/tools/db/HTTP-surface files changed (env/tool/schema parity), or `README.md`/`docker-readme.md` changed (drift review).

## Conventions

- Keep `agent-instructions.md` as the only hand-edited instructions file; never create divergent per-tool copies.
- Hook payloads: the VS Code extension sends nested JSON **strings** (`{"preToolUse":{"toolName","parameters"}}`); the CLI sends `{"tool_call":{"name","input"}}`. The script normalises both and fails open on anything malformed.
- CI pins Go `1.27.1` and `terraform_version: 1.11.4`; `go.mod` declares `go 1.26.0` — bump deliberately and keep them in sync.