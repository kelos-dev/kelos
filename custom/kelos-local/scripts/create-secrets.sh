#!/usr/bin/env bash
# Creates/updates the Kubernetes Secrets from secrets/kelos.env (idempotent).
set -euo pipefail
cd "$(dirname "$0")/.."
NS="${NAMESPACE:-default}"
set -a; source secrets/kelos.env; set +a
: "${GITHUB_TOKEN:?GITHUB_TOKEN is required}"

apply() { kubectl --context "${CTX:-kelos}" -n "$NS" create secret generic "$@" --dry-run=client -o yaml | kubectl --context "${CTX:-kelos}" apply -f -; }

apply github-token --from-literal=GITHUB_TOKEN="$GITHUB_TOKEN"

if [[ -n "${AWS_ACCESS_KEY_ID:-}" ]]; then
  : "${AWS_SECRET_ACCESS_KEY:?}" "${AWS_REGION:?}"
  args=(--from-literal=AWS_ACCESS_KEY_ID="$AWS_ACCESS_KEY_ID"
        --from-literal=AWS_SECRET_ACCESS_KEY="$AWS_SECRET_ACCESS_KEY"
        --from-literal=AWS_REGION="$AWS_REGION")
  [[ -n "${AWS_SESSION_TOKEN:-}" ]] && args+=(--from-literal=AWS_SESSION_TOKEN="$AWS_SESSION_TOKEN")
  apply bedrock-credentials "${args[@]}"
elif [[ -n "${CLAUDE_CODE_OAUTH_TOKEN:-}" ]]; then
  apply claude-credentials --from-literal=CLAUDE_CODE_OAUTH_TOKEN="$CLAUDE_CODE_OAUTH_TOKEN"
elif [[ -n "${ANTHROPIC_API_KEY:-}" ]]; then
  apply claude-credentials --from-literal=ANTHROPIC_API_KEY="$ANTHROPIC_API_KEY"
else
  echo "No model credentials in secrets/kelos.env; skipping (for Bedrock via SSO run: AWS_PROFILE=<profile> make bedrock-sso)" >&2
fi
