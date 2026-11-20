#!/usr/bin/env bash
# Verifies the in-cluster path: pod + bedrock-credentials Secret -> Bedrock InvokeModel (Converse, 5 tokens).
set -euo pipefail
CTX="${CTX:-kelos}"; NS="${NAMESPACE:-default}"
MODEL="${MODEL:-us.anthropic.claude-sonnet-5-5}"
kubectl --context "$CTX" -n "$NS" get secret bedrock-credentials >/dev/null \
  || { echo "Secret bedrock-credentials missing: run make bedrock-sso" >&2; exit 1; }
kubectl --context "$CTX" -n "$NS" delete pod bedrock-check --ignore-not-found >/dev/null
kubectl --context "$CTX" -n "$NS" run bedrock-check --rm -i --restart=Never \
  --image=public.ecr.aws/aws-cli/aws-cli:latest --overrides="$(cat <<JSON
{"spec":{"containers":[{"name":"bedrock-check","image":"public.ecr.aws/aws-cli/aws-cli:latest",
"args":["bedrock-runtime","converse","--model-id","$MODEL",
"--messages","[{\"role\":\"user\",\"content\":[{\"text\":\"ping\"}]}]",
"--inference-config","{\"maxTokens\":5}","--query","output.message.content[0].text","--output","text"],
"envFrom":[{"secretRef":{"name":"bedrock-credentials"}}]}]}}
JSON
)" && echo "OK: pod can invoke $MODEL on Bedrock"
