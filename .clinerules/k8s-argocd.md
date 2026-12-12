---
paths:
  - ".iac/k8s/**"
  - ".iac/k8s-loc/**"
  - ".iac/k8s-cloudsync/**"
  - ".iac/argocd/**"
---

# Kubernetes / ArgoCD Files Touched

The repo carries three manifest directories and four ArgoCD Applications. Only two of the manifest directories are live.

## Key Facts

- **`.iac/k8s/` is an orphan stub:** it holds only a `kustomization.yaml` whose resources (configmap, external-secrets, deployment, service, ingress) do not exist there — `kubectl kustomize .iac/k8s` fails, and nothing references the directory (the ArgoCD apps point at `k8s-loc` and `k8s-cloudsync`; CI paths-ignores its kustomization). Do not extend it; ask the maintainer before deleting it.
- **Live directories:** `.iac/k8s-loc/` (local cluster; ArgoCD app `cezzis-com-cocktails-mcp-loc`) and `.iac/k8s-cloudsync/` (cloud cluster; app `cezzis-com-cocktails-mcp-cloudsync`). Render both before finishing: `kubectl kustomize .iac/k8s-loc` and `kubectl kustomize .iac/k8s-cloudsync`.
- **The image-updater apps own the image tags:** `.iac/argocd/image-updater-{loc,cloudsync}.yaml` commit `newTag` bumps into the kustomizations ("build: automatic update of ..." commits). Never hand-edit a tag expecting it to stick; the updater rewrites it on the next scan.
- **CI paths-ignores the three `kustomization.yaml` files** — there is no workflow feedback for manifest changes; the local `kubectl kustomize` render is the gate.
- **The ArgoCD Application manifests are one-time human applies** (`kubectl apply -f https://raw.githubusercontent.com/.../.iac/argocd/*.yaml`, per the root README) — the PreToolUse hook blocks agent `kubectl apply|delete|replace|patch`.
- **ConfigMap holds non-secret env only** (`ENV`, `PORT`, upstream hosts/XKEY placeholders, `OAUTH_*` ids, `POSTGRES_*` host/user/db, `OTLP_*`, `INIT_*`, `LOG_LEVEL`); secrets come through `external-secrets.yml` (Key Vault / cluster secret store). Never put a secret value in a ConfigMap, Ingress or Application manifest.
- **The loc ConfigMap carries both provider configurations** (active Zitadel values with the previous Auth0 values commented out) — keep that history when rotating ids; the `OAUTH_ACCOUNTS_API_AUDIENCE` is the Accounts API's Zitadel project id (provisioned in cezzis-com-cocktails-auth), not a URL (unlike the Auth0 audience).
- **Consistency:** namespace `cezzis`, `app.kubernetes.io/part-of: cezzis` labels, `argocd.argoproj.io/sync-wave` annotations ordering resources — keep them as the existing files do; the container port in `deployment.yml` must match the ConfigMap `PORT` and the Dockerfile `EXPOSE`.