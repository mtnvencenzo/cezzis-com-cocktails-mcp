---
name: sync-generated-api-clients
description: 'Re-sync the oapi-codegen generated API clients (internal/api/{accountsapi,aisearch,cocktailsapi}) with the upstream OpenAPI specs. Use when an upstream Cezzis API changed, a generated client is out of date, or the build fails against a new upstream surface.'
argument-hint: 'Which upstream(s) changed: cocktails, accounts, aisearch — or "all".'
user-invocable: true
---

# Sync Generated API Clients

The MCP server consumes three upstream APIs through oapi-codegen-generated clients under `cocktails.mcp/src/internal/api/`. The clients are generated from **live specs served by the upstream services themselves** — not from checked-in OpenAPI documents:

| Client | gen.go spec URL | Upstream repo |
| --- | --- | --- |
| `cocktailsapi` | `http://localhost:7179/scalar/v1/openapi.json` | cezzis-com-cocktails-api (.NET) |
| `accountsapi` | `http://cezzis-accountsapi.127.0.0.1.sslip.io/scalar/openapi.json` | cezzis-com-accounts-api |
| `aisearch` | `http://cezzis-aisearch.127.0.0.1.sslip.io/scalar/openapi.json` | the AI search service |

## Steps

1. **Confirm the upstream change.** Check the upstream repo's OpenAPI surface (its Scalar endpoint or spec) for what changed: new/removed endpoints, request/response fields, security. Note which client(s) must be re-synced.

2. **Get the spec source running.** The `go:generate` lines pull from the **local** upstream services (ports/hosts above). Start the needed upstream(s) locally (cocktails-api on `:7179`; the accounts/aisearch k8s-loc services via sslip hosts). If a local upstream cannot run, point the `gen.go` URL at a reachable spec **deliberately and temporarily**, and revert the URL before finishing (prod specs need the `X-Key` header — oapi-codegen's fetch does not send it).

3. **Regenerate.** Run the matching target(s): `make gen-cocktails-api`, `make gen-accounts-api`, `make gen-aisearch-api` (each runs `go generate` in `cocktails.mcp/src`). The `oapi-codegen` tool is declared in `go.mod`'s `tool` directive, so `go generate` resolves it without a global install.

4. **Review the diff.** Only generated files (`*_gen.go`, clients) should change. Check that the per-client `*_api.yaml` codegen config still matches the spec (custom types, skip directives). Run `make fmt` + `make imports` (goimports local prefix `cezzis.com/cezzis-mcp-server`).

5. **Fix call sites.** If the surface changed, update the consumers: `internal/repos`, `internal/middleware`, `internal/tools/*_tool.go`, `internal/mcpserver`. New upstream capability that should surface as an MCP tool follows `.github/skills/add-mcp-tool/`.

6. **Gates.** `make standards` (tidy → fmt → imports → vet → lint → cover) must pass. `golangci-lint` findings are failures (max-issues 0).

7. **Commit style.** `chore(api-clients): Syncing client with latest on <upstream>` — matching the repo history. (Never commit automatically — the maintainer does.)

8. **Docs.** If the synced surface changes what the MCP server exposes or forwards: update the README "HTTP Endpoints"/"MCP Tools" tables and `mcp.http` in the same change.