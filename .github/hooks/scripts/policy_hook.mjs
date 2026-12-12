#!/usr/bin/env node
/**
 * Policy hook for AI agents working on cezzis-com-cocktails-mcp (Cline-native).
 *
 * This repo ships a Go MCP server plus Azure/Kubernetes infra. The state-changing
 * commands touch remote infrastructure (Azure, ACR, the clusters) or write secrets.
 * The PreToolUse policy therefore blocks remote mutations and lets read-only
 * equivalents through; the PostToolUse policy emits reminders.
 *
 * It is invoked by the executable hooks in `.clinerules/hooks/` (PreToolUse /
 * PostToolUse), which Cline runs for workspace projects. The event name is
 * passed as the first CLI argument because the Cline payload carries no
 * top-level event field.
 *
 * Accepted stdin payload shapes:
 *   - Cline VS Code extension: {"preToolUse": {"toolName": ..., "parameters": {...}}, ...}
 *   - Cline CLI / SDK:         {"tool_call": {"name": ..., "input": {...}}, ...}
 *   - Legacy home-grown:       {"toolName": ..., "toolArgs": {...}}
 *
 * Response contract printed to stdout:
 *   - allow: {} (or {"cancel": false})
 *   - block: {"cancel": true, "errorMessage": "<reason>"} (PreToolUse only)
 *   - PostToolUse reminders use {"additionalContext": ...}; surfaces that do
 *     not understand the key ignore it.
 */

const readStdin = async () => {
  let input = '';

  for await (const chunk of process.stdin) {
    input += chunk;
  }

  return input;
};

const safeParseJson = (value) => {
  if (!value) {
    return {};
  }

  try {
    return JSON.parse(value);
  } catch {
    return {};
  }
};

// The extension payload JSON-stringifies nested values (e.g. parameters);
// parse those back so deepFind can see through them. Strings that are not
// JSON are kept as-is (tool names, paths and commands must survive).
const normalize = (value) => {
  if (typeof value === 'string') {
    const stripped = value.trim();

    if (stripped.startsWith('{') || stripped.startsWith('[')) {
      try {
        return normalize(JSON.parse(stripped));
      } catch {
        return value;
      }
    }

    return value;
  }

  if (Array.isArray(value)) {
    return value.map(normalize);
  }

  if (value && typeof value === 'object') {
    return Object.fromEntries(Object.entries(value).map(([key, item]) => [key, normalize(item)]));
  }

  return value;
};

const deepFind = (value, targetKeys, found) => {
  if (Array.isArray(value)) {
    value.forEach((item) => deepFind(item, targetKeys, found));
    return;
  }

  if (value && typeof value === 'object') {
    for (const [key, item] of Object.entries(value)) {
      if (targetKeys.has(key)) {
        found.push(item);
      }

      deepFind(item, targetKeys, found);
    }
  }
};

const jsonOut = (payload) => {
  process.stdout.write(JSON.stringify(payload));
};

// ---------- main ----------
const eventName = (process.argv[2] ?? '').toLowerCase();

const raw = await readStdin();
let data = raw.trim() ? safeParseJson(raw) : {};

if (!data || typeof data !== 'object' || Array.isArray(data)) {
  data = {};
}

data = normalize(data);

// Normalize the tool name across payload shapes: preToolUse/postToolUse.toolName
// (extension), tool_call.name / tool_result.name (CLI), or legacy toolName.
let toolName = '';
for (const [sectionKey, nameKey] of [
  ['preToolUse', 'toolName'],
  ['postToolUse', 'toolName'],
  ['tool_call', 'name'],
  ['tool_result', 'name']
]) {
  const section = data[sectionKey];

  if (section && typeof section === 'object' && section[nameKey]) {
    toolName = String(section[nameKey]);
    break;
  }
}

if (!toolName && data.toolName) {
  toolName = String(data.toolName);
}

// Collect every candidate command from anywhere in the payload.
const commandCandidates = [];
deepFind(data, new Set(['command', 'commands']), commandCandidates);
const commands = [];

for (const item of commandCandidates) {
  if (typeof item === 'string') {
    commands.push(item);
  } else if (Array.isArray(item)) {
    item.forEach((entry) => {
      if (typeof entry === 'string') {
        commands.push(entry);
      } else if (entry && typeof entry === 'object' && entry.command) {
        commands.push(String(entry.command));
      }
    });
  } else if (item && typeof item === 'object' && item.command) {
    commands.push(String(item.command));
  }
}

const combinedCommands = commands.join('\n');

// Collect every candidate path from anywhere in the payload.
const pathCandidates = [];
deepFind(data, new Set(['filePath', 'file_path', 'path', 'filePaths', 'files']), pathCandidates);
const pathsText = `${JSON.stringify(data)}\n${pathCandidates.map((item) => String(item)).join('\n')}`;

// Tools that write or modify files. Cline's file-writing tool is `editor`;
// `apply_patch` and the legacy Roo/Cline names are kept for portability.
const EDIT_TOOLS = new Set(['editor', 'apply_patch', 'edit', 'create', 'str_replace_editor', 'write_to_file', 'replace_in_file']);

const block = (reason) => jsonOut({ cancel: true, errorMessage: reason });

// ---------- policy ----------
// Every remote mutation is a documented human step (root README: the ArgoCD
// applies; the cicd workflow: registry pushes and prod applies). Agents inspect
// with read-only commands and leave the mutations to CI or a human.
const cdPrefix = String.raw`(^|\n)\s*(?:cd\s+[^\n&]*&&\s*)?`;

const terraformMutating = new RegExp(
  String.raw`${cdPrefix}terraform\s+(apply|destroy|taint|import|state\s+(push|mv|move|rm|import))(\s|\n|$)`,
  'i'
);
const kubectlWrite = new RegExp(String.raw`${cdPrefix}kubectl\s+(apply|delete|replace|patch)(\s|\n|$)`, 'i');
const azKeyvaultSecretSet = new RegExp(String.raw`${cdPrefix}az\s+keyvault\s+secret\s+set(\s|\n|$)`, 'i');
const azContainerappWrite = new RegExp(
  String.raw`${cdPrefix}az\s+containerapp\s+(update|create|delete|revision\s+(restart|start|stop|deactivate)|replica\s+(restart|start|stop|deactivate))(\s|\n|$)`,
  'i'
);
const dockerPush = new RegExp(String.raw`${cdPrefix}docker\s+push(\s|\n|$)`, 'i');
// Never-commit policy: history-mutating git subcommands are blocked; read-only
// inspection (git log, git status, git diff, git show, git branch, git tag -l,
// git fetch, git reflog, bare git reset) passes through.
const gitHistoryMutation = /(^|[\s;&|])git\s+(?:commit|push|pull|merge|rebase|revert|cherry-pick|am|filter-branch|filter-repo|reset\s+\S|tag\s+(?!-l\b|--list\b|-n\b|--contains\b)\S)/i;

if (eventName === 'pretooluse') {
  if (gitHistoryMutation.test(combinedCommands)) {
    block(
      'Git history mutations are blocked by the repository never-commit policy. Agents must not run git commit, push, pull, merge, rebase, revert, cherry-pick, am, filter-branch/filter-repo, reset (with arguments), or tag creation/deletion. Read-only inspection (git log, git status, git diff, git show, git branch, git tag -l, git fetch, git reflog, bare git reset) is allowed. The user performs all history operations manually from their own terminal.'
    );
  } else if (terraformMutating.test(combinedCommands)) {
    block(
      'terraform apply/destroy/taint/import/state-mutating commands change remote state (Azure). Prod applies are CI-only (`terraform_deploy_prd` applies on `main` via the shared terraform-plan-and-apply workflow, state key cocktails/prd-cocktails-mcp.tfstate). Review with `terraform plan` / `terraform fmt` / `terraform validate`; ask the user before any state-changing command.'
    );
  } else if (kubectlWrite.test(combinedCommands)) {
    block(
      'kubectl apply/delete/replace/patch changes cluster state. The ArgoCD Application manifests and the k8s-loc/k8s-cloudsync deployments are human-applied steps (root README). Read-only inspection (`kubectl get`, `kubectl logs`, `kubectl kustomize`) is fine.'
    );
  } else if (azKeyvaultSecretSet.test(combinedCommands)) {
    block(
      'Key Vault secret values are written by CI (terraform keyvault-secrets*.tf) or by a human. Reading with `az keyvault secret show|get|list` is fine; writing secret values from an agent run is blocked.'
    );
  } else if (azContainerappWrite.test(combinedCommands)) {
    block(
      'az containerapp write verbs change the prod app (Azure Container Apps). Prod rolls are CI-only via the terraform deploy pipeline; read-only `az containerapp show|revision list|logs` is fine.'
    );
  } else if (dockerPush.test(combinedCommands)) {
    block(
      'docker push publishes to the shared ACR — registry publishing is CI-only (the cicd docker job pushes; docker_purge retains 3 tags). Build locally with `make docker-build` / `make compile-docker`; pushing is a CI step.'
    );
  } else {
    jsonOut({ cancel: false });
  }
} else if (eventName === 'posttooluse') {
  const goSourceEdit = /cocktails\.mcp\/src\/[^\n"]*?\.go\b/i.test(pathsText);
  const generatedEdit = /internal\/api\/[^\n"]*\.go/i.test(pathsText);
  const goModEdit = /go\.(mod|sum)\b/i.test(pathsText);
  const buildEdit = /makefile|Dockerfile/i.test(pathsText);
  const terraformEdit = /\.tf\b|\.tfvars\b/i.test(pathsText);
  const k8sEdit = /\.iac\/(k8s|k8s-loc|k8s-cloudsync|argocd)\//i.test(pathsText);
  const appSurfaceEdit = /internal\/(config|tools|db|repos|mcpserver|middleware|auth)\//i.test(pathsText);
  const docsEdit = /README\.md|docker-readme\.md|mcp\.http|http-client\.env\.json|\.vscode\//i.test(pathsText);

  const reminders = [];

  if (generatedEdit) {
    reminders.push(
      'Generated oapi-codegen clients changed (internal/api/**). Never hand-edit them — regenerate with `make gen-cocktails-api|gen-accounts-api|gen-aisearch-api` (the specs come from the local upstream services; see .github/skills/sync-generated-api-clients/). Run `make fmt` + `make imports` after regenerating, then the Go gates. Commit style: chore(api-clients): ...'
    );
  }

  if (goSourceEdit) {
    reminders.push(
      'Go source changed. Gates before finishing: `make vet`, `make lint` (golangci-lint; max-issues 0 — any finding is a failure), `make test` — or the full `make standards`. Keep generated clients untouched, config through internal/config (caarlos0/env), and never log per-session OAuth tokens.'
    );
  }

  if (goModEdit) {
    reminders.push(
      'go.mod/go.sum changed. Run `make tidy`; dependency bumps are deliberate (`make update` bumps everything with -u). The `tool` directive pins oapi-codegen; go.mod declares go 1.26.0 while CI builds with Go 1.27.1 — keep them in step deliberately.'
    );
  }

  if (buildEdit) {
    reminders.push(
      'The makefile/Dockerfile is CI\'s contract: go_mod_directory ./cocktails.mcp/src, go_main_directory cmd, go_output_directory dist/linux, executable cezzis-cocktails, CI Go 1.27.1. Changing layout/targets ⇒ update .github/workflows/cezzis-mcp-cicd.yaml in the same change. Docker builds use the repo-root context (root Dockerfile = local multi-stage; Dockerfile-CI = CI final stage; app port 7999, prod ingress target 8080).'
    );
  }

  if (terraformEdit) {
    reminders.push(
      'Terraform files changed. Gates: `terraform fmt -check -recursive .iac`, `terraform validate` (init -backend=false), plan review. Never apply/destroy/taint/import from an agent run — prod applies are CI-only (state key cocktails/prd-cocktails-mcp.tfstate; azurerm =4.58.0; CI terraform 1.11.4). The prod module blocks (aca/apim/availability) are commented out — enabling them is a deliberate change. Secrets go to Key Vault via keyvault-secrets*.tf, never tfvars.'
    );
  }

  if (k8sEdit) {
    reminders.push(
      'Kubernetes/ArgoCD manifests changed. CI paths-ignores the kustomization.yaml files — render locally: `kubectl kustomize .iac/k8s-loc` and `.iac/k8s-cloudsync`. The image-updater apps own the newTag (build: commits) — never hand-edit tags expecting them to stick. The ArgoCD Application applies are human steps (root README). ConfigMaps hold non-secret env only.'
    );
  }

  if (appSurfaceEdit) {
    reminders.push(
      'App-surface files changed (config/tools/db/repos/mcpserver/middleware/auth). Parity: new env setting ⇒ appsettings.go + test + README env sample + k8s ConfigMaps + prd.tfvars; new tool ⇒ README MCP Tools table + sidecar .http + mcp.http; schema changes are additive in internal/db/database.go (no migration framework); per-session tokens are never logged.'
    );
  }

  if (docsEdit) {
    reminders.push(
      'Documentation/HTTP-client files changed. Review for drift: README (HTTP Endpoints, MCP Tools, env sample, identity provider table, Repo Structure — its structure block still omits .iac/k8s-loc/k8s-cloudsync), docker-readme.md, and the rest-client environment trio (mcp.http / http-client.env.json / .vscode settings).'
    );
  }

  if (reminders.length) {
    jsonOut({ additionalContext: reminders.join('\n\n') });
  } else {
    jsonOut({});
  }
} else {
  jsonOut({});
}