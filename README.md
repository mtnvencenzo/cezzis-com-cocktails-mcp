# Cezzis.com Cocktails MCP Server

> Part of the broader Cezzis.com digital experience for discovering and sharing cocktail recipes with a broad community of cocktail enthusiasts and aficionados.

[![CI](https://github.com/mtnvencenzo/cezzis-com-cocktails-mcp/actions/workflows/cezzis-mcp-cicd.yaml/badge.svg?branch=main)](https://github.com/mtnvencenzo/cezzis-com-cocktails-mcp/actions/workflows/cezzis-mcp-cicd.yaml)
[![Release](https://img.shields.io/github/v/release/mtnvencenzo/cezzis-com-cocktails-mcp?include_prereleases)](https://github.com/mtnvencenzo/cezzis-com-cocktails-mcp/releases)
[![License](https://img.shields.io/badge/license-Proprietary-lightgrey)](LICENSE)
![Go](https://img.shields.io/badge/Go-1.26%2B-00ADD8?logo=go&logoColor=white)
[![Last commit](https://img.shields.io/github/last-commit/mtnvencenzo/cezzis-com-cocktails-mcp?branch=main)](https://github.com/mtnvencenzo/cezzis-com-cocktails-mcp/commits/main)
[![Issues](https://img.shields.io/github/issues/mtnvencenzo/cezzis-com-cocktails-mcp)](https://github.com/mtnvencenzo/cezzis-com-cocktails-mcp/issues)
[![Docs](https://img.shields.io/badge/docs-MCP-blue)](https://modelcontextprotocol.io)
[![Project](https://img.shields.io/badge/project-Cezzis.com%20Cocktails-181717?logo=github&logoColor=white)](https://github.com/users/mtnvencenzo/projects/2)
[![Website](https://img.shields.io/badge/website-cezzis.com-2ea44f?logo=google-chrome&logoColor=white)](https://www.cezzis.com)

This repository contains the Go-based MCP server for Cezzis.com cocktails. It exposes a streamable HTTP MCP interface that lets MCP clients search cocktail data, retrieve cocktail details, authenticate against the identity provider (Auth0 or Zitadel), and submit user ratings through the Cezzis platform APIs.


## Overview

The server is an integration layer, not the source of cocktail data. It registers MCP tools, forwards requests to the upstream Cocktails, AI Search, and Accounts APIs, stores authentication tokens in PostgreSQL per MCP session, and emits telemetry through OpenTelemetry.


Primary capabilities:

- Search cocktails by free text.
- Retrieve full cocktail details by cocktail ID.
- Start and manage OAuth device-flow authentication.
- Submit authenticated cocktail ratings.
- Expose health and MCP HTTP endpoints for local and deployed environments.

## Production Environment

![Complete Diagram](./.assets/cezzis-com-mcp-interactions.drawio.svg)

## Tech Stack

- Go 1.26 (per `go.mod`; CI builds with 1.27.1)
- Model Context Protocol over streamable HTTP via `mark3labs/mcp-go`
- OpenAPI-generated API clients for upstream Cezzis services
- OAuth device authorization flow (Auth0 or Zitadel, chosen by `OAUTH_PROVIDER`)
- PostgreSQL for MCP session token storage
- OpenTelemetry and zerolog for observability
- Kubernetes manifests for local deployed environments under `.iac/k8s-loc` and `.iac/k8s-cloudsync`
- Terraform for production Azure infrastructure under `.iac/terraform`

## Repo Structure

```text
.
├── .iac/
│   ├── argocd/      # Argo CD manifests for cluster sync
│   ├── k8s-loc/        # Kubernetes manifests for the local deployed environment
│   ├── k8s-cloudsync/  # Kubernetes manifests for the cloud-sync deployed environment
│   └── terraform/   # Production Azure infrastructure
├── .vscode/         # IDE launch configuration
├── cocktails.mcp/
│   ├── http-client.env.json
│   └── src/
│       ├── cmd/         # Application entry point
│       └── internal/
│           ├── api/     # Generated API clients
│           ├── auth/    # OAuth flow and token handling
│           ├── db/      # PostgreSQL connection and setup
│           ├── mcpserver/
│           ├── middleware/
│           ├── repos/
│           ├── telemetry/
│           └── tools/   # MCP tool definitions and handlers
├── Dockerfile
├── makefile
└── mcp.http
```

## HTTP Endpoints

| Method | Path | Description |
| --- | --- | --- |
| GET | `/mcp/v1/health/ping` | Basic health check returning `{"status": "ok"}` |
| GET | `/mcp/v1/health/readiness` | Readiness probe returning `{"status": "ready"}` |
| GET | `/mcp/v1/health/liveness` | Liveness probe returning `{"status": "alive"}` |
| GET | `/mcp/v1/health/version` | Build version response |
| GET | `/mcp/v1/mcp` | MCP probe endpoint returning `{"status":"ok", "sse":false}` |
| POST | `/mcp/v1/mcp` | Streamable HTTP MCP endpoint used by MCP clients |

Tool execution requests rely on the `Mcp-Session-Id` header so the server can associate requests with an MCP session.

## MCP Tools

| Tool | Description |
| --- | --- |
| `search_cocktails` | Searches cocktail data using the upstream AI Search API |
| `get_cocktail` | Returns detailed cocktail data for a specific cocktail ID |
| `convert_to_plaintext` | Converts markdown or HTML-rich content into plain text |
| `authentication_login_flow` | Starts the device login flow |
| `auth_status` | Returns the authentication state for the current MCP session |
| `authentication_logout_flow` | Clears tokens for the current MCP session |
| `cocktail_rate` | Submits a cocktail rating for an authenticated user |

### Language

`search_cocktails`, `get_cocktail` and `cocktail_rate` accept an optional `locale` argument (for example `de` or `de-AT,de;q=0.9,en;q=0.8`). It is forwarded to the upstream APIs as `Accept-Language`, so cocktails are searched and returned in that language and rating errors are localized. When the argument is omitted the `Accept-Language` header of the MCP HTTP request is used, and when neither is present the upstream default language applies. `get_cocktail` can return the default language when a translation is missing, so check the `locale` of the returned cocktail. Cezzis.com pages for non-default languages are prefixed with the locale (`/de/cocktails/<cocktailId>`).

## Getting Started: Go Environment Setup

On a fresh machine (e.g. a new Ubuntu install), install Go from the official upstream tarball rather than the distro package manager, since apt-provided Go versions are often out of date or mismatched with the version this project targets (Go 1.26+; CI builds with 1.27.1). Install into `/usr/local/go`, the standard location recommended by the official Go docs, so `go` is available to every user on the machine.

```bash
# 1. Download the official Go tarball (check https://go.dev/dl/ for the latest version)
cd /tmp
curl -LO https://go.dev/dl/go1.27.1.linux-amd64.tar.gz

# 2. Remove any previous install and extract the new one to /usr/local
sudo rm -rf /usr/local/go
sudo tar -C /usr/local -xzf go1.27.1.linux-amd64.tar.gz

# 3. Make Go available to all users via a system-wide PATH entry
echo 'export PATH="$PATH:/usr/local/go/bin"' | sudo tee /etc/profile.d/go.sh
sudo chmod +x /etc/profile.d/go.sh

# 4. Re-login or source it, then verify
source /etc/profile.d/go.sh
go version
```

To upgrade Go in the future: repeat steps 1–2 (`sudo rm -rf /usr/local/go` then extract the new tarball). The PATH entry doesn't change. Each user's own `go install` binaries land in their own `$HOME/go/bin`, so add `export PATH="$PATH:$HOME/go/bin"` per-user for tools like `golangci-lint`.

To upgrade Go in the future: repeat steps 1–2 (`sudo rm -rf /usr/local/go` then extract the new tarball). The PATH entry doesn't change. Each user's own `go install` binaries land in their own `$HOME/go/bin`, so add `export PATH="$PATH:$HOME/go/bin"` per-user for tools like `golangci-lint`.

### Required Go tools

The `makefile` targets (`lint`, `imports`, `cover`, `gen-*-api`) depend on these tools:

```bash
go install github.com/oapi-codegen/oapi-codegen/v2/cmd/oapi-codegen@latest
go install github.com/golangci/golangci-lint/v2/cmd/golangci-lint@latest
go install golang.org/x/tools/...@latest
go install github.com/incu6us/goimports-reviser/v3@latest
go install github.com/quantumcycle/go-ignore-cov@latest
go install github.com/t-yuki/gocover-cobertura@latest
cd /usr/local && sudo curl -sSfL https://raw.githubusercontent.com/dotenv-linter/dotenv-linter/master/install.sh | sudo sh -s
```

Also install `make` if it isn't already present (`sudo apt install build-essential`).

## Quick Start

### Prerequisites

- Go 1.26+
- PostgreSQL
- Valid values for the upstream API hosts and subscription keys
- OAuth settings (identity provider, domain, client id, audience) if you want to use authenticated tools

### 1. Configure environment

Create a `.env` file in `cocktails.mcp/src` with the values your environment needs:

```env
PORT=7999
ENV=loc

COCKTAILS_API_HOST=https://your-host/cocktails
COCKTAILS_API_XKEY=replace-me

ACCOUNTS_API_HOST=https://your-host/accounts
ACCOUNTS_API_XKEY=replace-me

AISEARCH_API_HOST=https://your-host/search
AISEARCH_API_XKEY=replace-me

OAUTH_PROVIDER=auth0
OAUTH_DOMAIN=your-tenant.us.auth0.com
OAUTH_NATIVE_CLIENT_ID=replace-me
OAUTH_ACCOUNTS_API_AUDIENCE=https://api.cezzis.com/accounts
OAUTH_SCOPES=openid offline_access profile email read:owned-account write:owned-account

CEZZIS_BASE_URL=https://www.cezzis.com

POSTGRES_HOST=localhost
POSTGRES_PORT=5432
POSTGRES_DB=cezzis_cocktails_mcp
POSTGRES_USER=postgres
POSTGRES_PASSWORD=replace-me
POSTGRES_USE_TLS=false
```

#### Identity provider

`OAUTH_PROVIDER` selects the identity provider the device flow signs in with: `auth0` (the default) or `zitadel`. Moving between them is a configuration change only.

| Setting | Auth0 | Zitadel |
| --- | --- | --- |
| `OAUTH_DOMAIN` | `login.cezzis.com` | `auth.cezzis.com` (a full URL such as `http://localhost:18080` also works, for a local instance) |
| `OAUTH_NATIVE_CLIENT_ID` | Native application client id | Native application client id (device code and refresh token grants, no client secret) |
| `OAUTH_ACCOUNTS_API_AUDIENCE` | API identifier, sent as `audience` | id of the Accounts API project, requested as an audience scope |
| `OAUTH_SCOPES` | `openid offline_access profile email read:owned-account write:owned-account` | leave empty: the standard scopes are used and `offline_access` and the audience scope are added |

With Zitadel the access token is a JWT (set on the application) whose audience contains the Accounts API project, and refreshing it keeps the original scopes.

### 2. Build and run

```bash
make compile
./cocktails.mcp/dist/linux/cezzis-cocktails
```

The server listens on the configured `PORT`. By default that is `7999`.

### 3. Run from VS Code

For IDE-based debugging, use the launch configuration in `.vscode/launch.json`. It runs the Go application from `cocktails.mcp/src/cmd` with local environment loading enabled.

### 4. Optional local Kubernetes deployment

The manifests in `.iac/k8s-loc` and `.iac/k8s-cloudsync` are for locally deployed environments. They define the Deployment, Service, Ingress, ConfigMap, and ExternalSecret wiring used when running the app in a local cluster.

To sync that setup through Argo CD:

```shell
# loc app
kubectl apply -f https://raw.githubusercontent.com/mtnvencenzo/cezzis-com-cocktails-mcp/refs/heads/main/.iac/argocd/cezzis-com-cocktails-mcp-loc.yaml

# loc image updater
kubectl apply -f https://raw.githubusercontent.com/mtnvencenzo/cezzis-com-cocktails-mcp/refs/heads/main/.iac/argocd/image-updater-loc.yaml

# cloudsync app
kubectl apply -f https://raw.githubusercontent.com/mtnvencenzo/cezzis-com-cocktails-mcp/refs/heads/main/.iac/argocd/cezzis-com-cocktails-mcp-cloudsync.yaml

# cloudsync image updater
kubectl apply -f https://raw.githubusercontent.com/mtnvencenzo/cezzis-com-cocktails-mcp/refs/heads/main/.iac/argocd/image-updater-cloudsync.yaml
```

## Production Notes

Production infrastructure for this application is defined in `.iac/terraform`. In production, the MCP app is hosted in Azure Container Apps, sits behind Azure API Management, and is reached externally through Azure Front Door.

## AI-Assisted Development

This repo carries AI-assistant configuration: `.github/agent-instructions.md` is the canonical, tool-neutral source (with `.github/copilot-instructions.md` symlinked to it), `.clinerules/` holds the Cline rules (always-on + path-conditional) and the policy hooks, and `.github/skills/` holds the SOPs (`sync-generated-api-clients`, `add-mcp-tool`). See [`.github/README.md`](.github/README.md) for the layout and the hook policy. Enable **Hooks** in Cline's feature settings per workspace to activate the PreToolUse/PostToolUse policy.

## License

This project is proprietary software. All rights reserved. See [LICENSE](LICENSE) for details.
