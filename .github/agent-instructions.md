# Agent Instructions — cezzis-com-cocktails-mcp

This file is the canonical, tool-neutral source of AI-assistant instructions for this repository. `.github/copilot-instructions.md` and `.clinerules/00-core.md` (plus the `.cursorrules` / `.cline` / `.cursor` symlinks) point here or mirror its entry points — edit this file, never the symlinks.

## What this repository is

The Go MCP server for cezzis.com cocktails: a Model Context Protocol server over streamable HTTP (`mark3labs/mcp-go`) that lets MCP clients search cocktails, fetch details, sign in via OAuth device flow (Auth0 **or** Zitadel, `OAUTH_PROVIDER`) and submit ratings. It is an **integration layer**, not the source of cocktail data: it forwards to the Cocktails, Accounts and AI Search APIs, stores per-session user tokens in PostgreSQL, and emits OpenTelemetry telemetry. Go module `cezzis.com/cezzis-mcp-server` lives under `cocktails.mcp/src` (entry point `cmd/`, everything else under `internal/`).

### Environments

| Environment | Where it runs | Config source |
| --- | --- | --- |
| local | `make compile` → `./cocktails.mcp/dist/linux/cezzis-cocktails` (`PORT`, default 7999) | tracked `cocktails.mcp/src/.env`, `.env.loc`, `.env.test` (non-secret values only) + `make copyenv` |
| k8s-loc | local cluster, ArgoCD app `cezzis-com-cocktails-mcp-loc` → `.iac/k8s-loc` | ConfigMap + ExternalSecrets |
| k8s-cloudsync | cloud cluster, ArgoCD app `...-cloudsync` → `.iac/k8s-cloudsync` | ConfigMap + ExternalSecrets |
| prd | Azure Container Apps behind APIM/Front Door (`/prd/cocktails/mcp/v1/...`) | `.iac/terraform` — **currently commented out** (see Terraform discipline) |

Note: the orphan stub `.iac/k8s/` (a lone `kustomization.yaml` referencing non-existent resources) was deleted on 2026-12-12 with maintainer approval. The live kustomizations are `.iac/k8s-loc/` and `.iac/k8s-cloudsync/`.

## Toolchain

- Go: `go.mod` declares `go 1.26.0`; CI builds with Go `1.27.1`. Install Go from the official tarball (root README has the steps); the README's "Go 1.25.1+" mention is legacy drift — go.mod governs.
- Lint/format: `golangci-lint` v2 (`.golangci.yaml`: govet, staticcheck, errcheck, unused, gocyclo min-complexity 18, revive; errcheck+staticcheck excluded for `_test.go`; max-issues 0 — any finding is a failure), `gofmt -s`, `goimports-reviser` (local prefix `cezzis.com/cezzis-mcp-server`), `dotenv-linter`.
- Codegen: `oapi-codegen` v2, declared as a `go.mod` `tool` directive (resolved by `go generate`, no global install needed).
- Terraform: CI pins `terraform_version: 1.11.4`; local Terraform must be >= 1.11. azurerm provider pinned `= 4.58.0`.

## Validation gates

Run before finishing any change (the makefile targets are the contract):

1. **Go:** `make standards` (tidy → fmt → imports → vet → lint → cover) for anything substantial; at minimum `make vet` + `make lint` + `make test`. `make lint` runs `golangci-lint run --fix` — review what it fixed.
2. **Terraform (when `.iac/terraform` or the makefile changes):** `terraform fmt -check -recursive .iac` and `terraform validate` (via `init -backend=false`). Never apply (see below).
3. **Kubernetes (when `.iac/k8s*/` or `.iac/argocd/` changes):** `kubectl kustomize .iac/k8s-loc` and `kubectl kustomize .iac/k8s-cloudsync` must render.
4. **Docs drift:** review the root `README.md` (HTTP Endpoints, MCP Tools, env sample, identity provider table, Repo Structure) and `docker-readme.md` whenever an endpoint, tool, env var, target or path changes.

## Go code discipline

- **Layout:** `cocktails.mcp/src/cmd` (entry point), `internal/{api,auth,background,config,db,environment,mcpserver,middleware,repos,telemetry,testutils,tools}`. Keep packages as they are; new cross-cutting code goes under `internal/`.
- **Generated clients:** `internal/api/{accountsapi,aisearch,cocktailsapi}` are oapi-codegen output pulled from the **local upstream services'** live specs (see `.clinerules/go-mcp.md` and the `sync-generated-api-clients` skill). Never hand-edit them; regenerate with `make gen-*`; commit as `chore(api-clients): ...`.
- **Config:** `internal/config/appsettings.go` (caarlos0/env v11, `envDefault` tags; godotenv loads `.env` from the executable directory). A new setting means: struct field + doc comment, test coverage, README env sample, k8s ConfigMaps, and `prd.tfvars` parity. Never read `os.Getenv` directly outside `internal/config`/`internal/environment`.
- **Identity:** `internal/config/oauth_provider.go` + `internal/auth` abstract the device flow across Auth0 and Zitadel. Provider differences are configuration (README's identity table), not code paths — keep it that way.
- **Data:** the PostgreSQL schema is in code (`internal/db/database.go`, CREATE TABLE — no migration framework); keep changes additive and deliberate. `internal/repos/postgres_token_repository.go` stores per-session user OAuth tokens — never log token values or put them in error messages/telemetry attributes.
- **Tests:** `*_test.go` next to the code (package `*_test` external where the existing files do); config tests use `internal/testutils.LoadEnvironment`. `stretchr/testify` is available.

## MCP tools & HTTP surface

- Tools: `internal/tools/*_tool.go` (+ sidecar `*_tool.go.http`, tests where meaningful), registered in `internal/mcpserver`. `locale.go` maps the optional `locale` tool argument to `Accept-Language` for upstream calls — tools returning content follow that pattern. New/changed tool ⇒ README "MCP Tools" table + `mcp.http` in the same change (skill: `add-mcp-tool`).
- HTTP routes (`/mcp/v1/health/{ping,readiness,liveness,version}`, `/mcp/v1/mcp`) are listed in the README table — keep both in step; the ACA probes (when enabled) hit liveness/readiness.

## Identity discipline (Auth0 / Zitadel)

- `OAUTH_PROVIDER` selects the identity provider for the device flow: `auth0` (default in code) or `zitadel`. Moving between them is a configuration change only — never fork code paths per provider.
- The **Zitadel native app `cezzis-mcp`** (device code + refresh token grants, no client secret; also Authorization Code with PKCE) is provisioned in **cezzis-com-cocktails-auth** (`.iac/terraform-zitadel/apps.tf`, output `client_ids.mcp`). Its client id is this repo's `OAUTH_NATIVE_CLIENT_ID` (k8s ConfigMap / `prd.tfvars` / local `.env`). Rotate there first, then update every consumer here.
- `OAUTH_ACCOUNTS_API_AUDIENCE`: for Zitadel it is the Accounts API **project id** (numeric); for Auth0 it is the API **identifier URL**. `OAUTH_SCOPES`: empty for Zitadel (standard scopes + `offline_access` + audience scope are added by the app); the explicit scope list for Auth0. The README identity-provider table documents both — keep it truthful.
- Per-session user tokens live in PostgreSQL (`internal/repos`, schema in `internal/db/database.go`). Never log token values; keep them out of error messages and telemetry attributes.

## Cross-repo contracts

- **Upstream OpenAPI clients:** `internal/api/*` are generated from the upstream services' live specs (cezzis-com-cocktails-api on `:7179`, accounts/aisearch on the sslip k8s-loc hosts). When an upstream surface changes: regenerate (skill `sync-generated-api-clients`), commit `chore(api-clients): ...`.
- **Zitadel ids** (native client id, Accounts API audience) originate in cezzis-com-cocktails-auth; the login UI in cezzis-com-cocktails-zitadel-login renders the device flow for users — the auth repo's `rollout-zitadel-version` skill keeps the IdP and login UI aligned.
- **Language lists are owned elsewhere:** the MCP server has no locale catalog — `internal/tools/locale.go` forwards the tool's optional `locale` argument to the upstreams as `Accept-Language` (generic pass-through). Keep it that way; the canonical lists live in cezzis-com-cocktails-nextjs (`SUPPORTED_LOCALES`) and the auth repo's `zitadel-config/message-texts.json`.
- **Image tags:** CI pushes `sha`, semver and `latest` to `acrveceusgloshared001.azurecr.io/cocktailsmcp`; the ArgoCD image-updater apps commit the tag into the kustomizations. `docker_purge` retains 3 tags.
- **Prod external route:** `https://www.cezzis.com/prd/cocktails/mcp/v1/...` (Front Door → APIM → Container Apps). The APIM operations for this service (`​.iac/terraform/apim-api.tf`) are currently commented out together with the prod modules — any endpoint change must keep that file in parity when they are re-enabled.

## Versioning & commits

- Commit style (repo history): `type(scope): Sentence case description` — e.g. `feat(zitadel): ...`, `chore(api-clients): ...`, `feat(localization): ...`. The image updater adds `build: automatic update of ...` commits on main — expected noise, not a pattern to copy by hand.
- GitVersion: `ContinuousDelivery`, no tag prefix, semver bump messages via `+semver:` commit bodies (see `GitVersion.yml`).
- **Never commit automatically** — the maintainer commits (see the Git policy in `.clinerules/00-core.md`).

## Documentation drift

Review in the same change wave as behaviour:

- `README.md`: HTTP Endpoints table, MCP Tools table, env sample, identity provider table, Repo Structure (the structure block and the Go-version lines were brought in step on 2026-12-12: structure lists `k8s-loc`/`k8s-cloudsync`, versions read 1.26+ with CI 1.27.1 — keep them that way).
- `docker-readme.md`: the docker build/run commands (context is the **repo root**).
- `mcp.http` + `cocktails.mcp/http-client.env.json` + `.vscode/settings.json` rest-client environments: keep environment names/hosts in step.

## AI-assistant layout

| Path | Role |
| --- | --- |
| `.github/agent-instructions.md` | This file — canonical. |
| `.github/copilot-instructions.md` | Symlink → agent-instructions.md. |
| `.github/skills/` | SOPs (`sync-generated-api-clients`, `add-mcp-tool`); symlinked as `.cline/skills` and `.cursor/skills`. |
| `.github/hooks/scripts/policy_hook.mjs` | The one policy hook; entry points `.clinerules/hooks/{Pre,Post}ToolUse` (symlinked as `.cline/hooks/*.sh`). |
| `.clinerules/00-core.md` | Always-on Cline rules; `.cursorrules` is a symlink to it. |
| `.clinerules/{terraform,k8s-argocd,go-mcp}.md` | Path-conditional Cline rules. |
| `.github/README.md` | Layout/policy reference for the whole setup. |

## Terraform discipline

- **Never run `terraform apply`, `destroy`, `taint`, `import` or state-mutating `terraform state` calls** — the PreToolUse hook blocks them. Prod applies are CI-only (`terraform_deploy_prd` in the cicd workflow, applying on `main` only, with `-var image_tag=${{ github.sha }}`). Agents run fmt/validate/plan-style reads; a local plan needs Azure credentials and backend init — a human-confirmed step.
- **State key:** `cocktails/prd-cocktails-mcp.tfstate` in `stveceusterraformstat001` / `terraform-cocktails` container (rg `rg-vec-eus-administration-001`). Never commit state, `*.tfplan`, `*.plan.txt` or the lock file.
- **Provider pins:** `hashicorp/azurerm = 4.58.0`; CI `terraform_version: 1.11.4` — bump deliberately, keep in sync. Shared modules come from `mtnvencenzo/Terraform-Modules` over SSH (`git::ssh://...`).
- **The prod module blocks are commented out** (`aca.tf`, `apim-api.tf`, `availability_test.tf`, and CI's `verify_prd` job mirrors that). This repo's Terraform currently provisions data sources/variables/Key Vault secrets only. Re-enabling the modules is a deliberate infrastructure change: uncomment, plan, human review, CI applies — never silently.
- **Secrets never live in `.tf`/`.tfvars`:** `keyvault-secrets.tf` / `keyvault-secrets-onprem.tf` generate values (`random_password`) into Key Vault; `environment_vars/prd.tfvars` holds non-secret configuration only (`oauth_*` ids, `postgres_*` host/db/port, `allowed_origins`, `app_url`, `environment`, `exposed_port`). `image_tag` is injected by CI, not in the tfvars.

## Kubernetes / ArgoCD discipline

- **Live manifest dirs:** `.iac/k8s-loc` (local cluster) and `.iac/k8s-cloudsync` (cloud cluster), each a kustomization (configmap, external-secrets, deployment, service, ingress). `.iac/k8s/` is an orphan stub — see above; do not extend it.
- **CI paths-ignores the three `kustomization.yaml` files** — no workflow feedback; the local render (`kubectl kustomize .iac/k8s-loc` / `.iac/k8s-cloudsync`) is the gate.
- **The image-updater apps own the image tags:** `.iac/argocd/image-updater-{loc,cloudsync}.yaml` commit `newTag` bumps ("build: automatic update of ..." commits). Never hand-edit a tag expecting it to stick.
- **The ArgoCD Application manifests are one-time human applies** (README documents the `kubectl apply -f https://raw.githubusercontent.com/...` steps) — the hook blocks agent `kubectl apply|delete|replace|patch`; `kubectl get|logs|kustomize` pass.
- **ConfigMap holds non-secret env only**; secrets arrive via `external-secrets.yml`. The loc ConfigMap keeps the previous Auth0 OAuth values commented under the active Zitadel ones — preserve that history when rotating ids. Namespace `cezzis`, `app.kubernetes.io/part-of: cezzis` labels and `sync-wave` annotations: keep as the existing files do.