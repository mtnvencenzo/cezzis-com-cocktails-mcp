---
paths:
  - ".iac/**/*.tf"
  - ".iac/**/environment_vars/*.tfvars"
  - "makefile"
---

# Terraform Files Touched

Terraform changes in this repository are part of the deployed contract: `.iac/terraform` provisions the prod Azure footprint (Container Apps, APIM, Key Vault secrets, availability test) behind Front Door.

## Key Gates

- **Never run `terraform apply`, `destroy`, `taint`, `import` or state-mutating `terraform state` calls** — the PreToolUse hook blocks them. Prod applies are CI-only (`terraform_deploy_prd` in `.github/workflows/cezzis-mcp-cicd.yaml`, applying on `main` only via the shared `terraform-plan-and-apply` workflow with `allow_deploy` gated on the event/branch). Agents run fmt/validate/plan-style reads only; a local plan needs Azure credentials and backend init — a human-confirmed step.
- **Format and validate before finishing:** `terraform fmt -check -recursive .iac` and `terraform validate` (via `init -backend=false`).
- **State key:** `cocktails/prd-cocktails-mcp.tfstate` in the shared `stveceusterraformstat001` storage account / `terraform-cocktails` container (resource group `rg-vec-eus-administration-001`). Never commit state, `*.tfplan`, `*.plan.txt` or the lock file.
- **`image_tag` is injected by CI** (`-var image_tag=${{ github.sha }}`) — it is not in `prd.tfvars`. The tfvars hold non-secret configuration only (`oauth_*`, `postgres_*`, `allowed_origins`, `app_url`, `environment`, `exposed_port`).
- **Secrets never live in `.tf` or `.tfvars`:** values are generated into Key Vault by Terraform (`keyvault-secrets.tf`, `keyvault-secrets-onprem.tf` via `random_password`) and consumed through ExternalSecrets in the clusters.
- **Provider pins:** `hashicorp/azurerm = 4.58.0`; the workflow pins `terraform_version: 1.11.4` — bump deliberately and keep them in sync.
- **The prod module blocks are currently commented out** (`aca.tf`, `apim-api.tf`, `availability_test.tf`; the commented `verify_prd` job in CI mirrors that). Re-enabling them is a deliberate infrastructure change: uncomment, plan, have a human review, and let CI apply — never silently.
- **Shared modules come from `mtnvencenzo/Terraform-Modules` via SSH** (`git::ssh://...`): the container-app, apim-api, apim-cors-policy-fragment and appinsights-availability-test modules. Confirm the module carries the inputs you pass before relying on them.