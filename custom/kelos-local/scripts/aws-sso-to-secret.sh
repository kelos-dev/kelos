#!/usr/bin/env bash
# Exports temporary credentials from an AWS SSO profile into the bedrock-credentials Secret.
# Usage: AWS_PROFILE=<your-sso-profile> ./scripts/aws-sso-to-secret.sh   (re-run when SSO creds expire)
set -euo pipefail
: "${AWS_PROFILE:?set AWS_PROFILE}"
CTX="${CTX:-kelos}"; NS="${NAMESPACE:-default}"; REGION="${AWS_REGION:-us-east-1}"
if ! aws sts get-caller-identity --profile "$AWS_PROFILE" >/dev/null 2>&1; then
  if [[ "${NONINTERACTIVE:-0}" == "1" ]]; then
    msg="AWS SSO session expired for $AWS_PROFILE: run 'aws sso login --profile $AWS_PROFILE'"
    echo "$msg" >&2
    command -v osascript >/dev/null && osascript -e "display notification \"$msg\" with title \"Kelos Bedrock\""
    exit 1
  fi
  aws sso login --profile "$AWS_PROFILE"
fi
eval "$(aws configure export-credentials --profile "$AWS_PROFILE" --format env)"
kubectl --context "$CTX" -n "$NS" create secret generic bedrock-credentials \
  --from-literal=AWS_ACCESS_KEY_ID="$AWS_ACCESS_KEY_ID" \
  --from-literal=AWS_SECRET_ACCESS_KEY="$AWS_SECRET_ACCESS_KEY" \
  --from-literal=AWS_SESSION_TOKEN="${AWS_SESSION_TOKEN:-}" \
  --from-literal=AWS_REGION="$REGION" --dry-run=client -o yaml | kubectl --context "$CTX" apply -f -
echo "bedrock-credentials updated (expires: ${AWS_CREDENTIAL_EXPIRATION:-unknown})"
