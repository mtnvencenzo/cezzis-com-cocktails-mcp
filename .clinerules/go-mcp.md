---
paths:
  - "cocktails.mcp/src/**"
  - "Dockerfile"
  - "Dockerfile-CI"
  - "mcp.http"
  - ".vscode/**"
  - "makefile"
---

# Go Source / App Files Touched

## Go Gates

- Run the makefile gates before finishing: `make tidy`, `make fmt` (gofmt -s), `make imports` (goimports-reviser, local prefix `cezzis.com/cezzis-mcp-server`), `make vet`, `make lint` (golangci-lint run --fix + dotenv-linter fix), `make test` / `make cover` — or the full `make standards`.
- `.golangci.yaml` (v2): govet, staticcheck, errcheck, unused, gocyclo (min-complexity 18), revive (exported, var-naming, error-naming, ...); errcheck+staticcheck are excluded for `_test.go`; `max-issues-per-linter: 0` / `max-same-issues: 0` — treat any finding as a failure.
- Config loading: `internal/config/appsettings.go` (caarlos0/env v11 with `envDefault`; godotenv loads `.env` from the executable directory). A new setting means: struct field + doc comment, `appsettings_test.go` coverage, the README env sample, the k8s ConfigMaps, and `prd.tfvars` (when the prod modules are enabled).

## Generated API Clients

- `internal/api/{accountsapi,aisearch,cocktailsapi}` are oapi-codegen output. The `go:generate` lines in each `gen.go` pull the live spec from the **local** upstream services (`http://cezzis-accountsapi.127.0.0.1.sslip.io/scalar/openapi.json`, `http://cezzis-aisearch.127.0.0.1.sslip.io/scalar/openapi.json`, `http://localhost:7179/scalar/v1/openapi.json`).
- **Never hand-edit generated files.** Regenerate with `make gen-cocktails-api` / `make gen-accounts-api` / `make gen-aisearch-api` (upstreams must be running, or adjust the gen.go URL deliberately); commit as `chore(api-clients): ...`. Follow `.github/skills/sync-generated-api-clients/`.

## MCP Tools & HTTP Surface

- Tools live in `internal/tools/*_tool.go`, each with a sidecar `*_tool.go.http` and (where meaningful) a `_test.go`. `locale.go` maps the optional `locale` tool argument to `Accept-Language` for the upstream calls — tools that return content follow that pattern.
- New/changed tool ⇒ README "MCP Tools" table + `mcp.http` in the same change. Endpoint changes ⇒ README "HTTP Endpoints" table.

## Data & Secrets

- The PostgreSQL schema is **in code** (`internal/db/database.go`, CREATE TABLE — no migration framework); changes are additive and deliberate. `internal/repos/postgres_token_repository.go` stores per-session user OAuth tokens — never log token values, and keep token handling out of error messages/telemetry attributes.

## Build & Runtime

- Two Dockerfiles at the repo root: `Dockerfile` (local multi-stage: golang:1.27 builder runs `make compile`, alpine final, non-root user, EXPOSE 7999, CMD `--http :7999`) and `Dockerfile-CI` (final stage only; CI's go-build workflow produces the binary; EXPOSE 8080+7999). The commented `aca.tf` targets ingress port 8080.
- The makefile is CI's contract: `go_mod_directory: ./cocktails.mcp/src`, `go_main_directory: cmd`, `go_output_directory: dist/linux`, executable `cezzis-cocktails`, CI Go `1.27.1`. Changing layout, targets or the executable name ⇒ update `.github/workflows/cezzis-mcp-cicd.yaml` in the same change.
- `docker-build` in the makefile and `docker-readme.md` must build from the **repo root** context (`docker build -t cocktails-mcp -f ./Dockerfile .`) — the Dockerfiles are not under `cocktails.mcp/`.
- `.vscode/` carries rest-client environments (`settings.json`) plus `mcp.http` / `cocktails.mcp/http-client.env.json` — keep environment names/hosts in step when adding one.