---
name: add-mcp-tool
description: 'Add a new MCP tool to the cezzis-com-cocktails-mcp server end to end: tool file, server wiring, sidecar .http, tests, locale forwarding, README table. Use when asked to add or change an MCP tool.'
argument-hint: 'The tool to add: name, what it does, whether it needs auth and/or a locale argument.'
user-invocable: true
---

# Add an MCP Tool

Tools live in `cocktails.mcp/src/internal/tools/`. Each tool is a `*_tool.go` file with a sidecar `*_tool.go.http` (REST-client probes) and — where the logic is non-trivial — a `*_test.go`. Follow the existing pattern (e.g. `cocktail_search_tool.go`, `auth_login_tool.go`) rather than inventing a new one.

## Steps

1. **Define the contract.** Tool name (snake_case, matching the README table: `search_cocktails`, `get_cocktail`, `cocktail_rate`, ...), description, input schema, and two questions that shape the file:
   - **Needs auth?** Tools that act for a user (`cocktail_rate`, the auth tools) read the session's tokens — from the MCP session id (`Mcp-Session-Id` header) via the token repository (`internal/repos/postgres_token_repository.go`, PostgreSQL per session). Never log token values.
   - **Takes `locale`?** Content/rating tools accept an optional `locale` argument forwarded upstream as `Accept-Language` — reuse `internal/tools/locale.go` for the mapping; do not invent a second mechanism.

2. **Implement** `internal/tools/<name>_tool.go` following the existing tools: tool definition + handler, upstream call through the generated client in `internal/api/*` (if the upstream endpoint does not exist yet, run `.github/skills/sync-generated-api-clients/` first), errors returned as MCP tool errors (not panics).

3. **Wire it into the server** where the existing tools are registered (`internal/mcpserver`) so it is listed in `tools/list`.

4. **Sidecar `.http`.** Add `<name>_tool.go.http` next to the tool (the pattern the other tools use) and an entry in the root `mcp.http` when the tool is reachable over the HTTP surface; keep `cocktails.mcp/http-client.env.json` / `.vscode/settings.json` rest-client environments in step if a new environment is involved.

5. **Tests.** Add `<name>_tool_test.go` where the handler has logic (see `cocktail_search_tool_test.go`, `cocktail_get_tool_test.go`); config-level changes follow `internal/config/appsettings_test.go` (testutils.LoadEnvironment pattern). `errcheck`/`staticcheck` are excluded for `_test.go`, but `govet`/`unused`/`revive` still apply.

6. **Config parity.** If the tool needs a new setting (host, key, flag): `internal/config/appsettings.go` (+ test) → README env sample → `.iac/k8s-loc/configmap.yml` + `.iac/k8s-cloudsync/configmap.yml` → `prd.tfvars` (when the prod modules are enabled). The PostToolUse hook reminds about this on every config edit.

7. **Docs.** Update the README "MCP Tools" table (and the Overview capability list if the tool is a new capability class); review "HTTP Endpoints" if a new route appears.

8. **Gates before finishing.** `make standards` green; `go test ./...` green; manual smoke through `mcp.http` or an MCP client against a locally running server (`make compile && ./cocktails.mcp/dist/linux/cezzis-cocktails`, `PORT=7999`).