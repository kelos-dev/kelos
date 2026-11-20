#!/usr/bin/env bash
# Verifies the real path: a pod using the agent ServiceAccount (IRSA) -> assumed role -> Bedrock Converse.
set -euo pipefail
CTX="${CTX:?set CTX to the EKS kube context}"; NS="${NAMESPACE:-default}"
SA="${SERVICE_ACCOUNT:-bedrock-agent}"; REGION="${AWS_REGION:-us-east-1}"
MODEL="${MODEL:-us.anthropic.claude-sonnet-5-5}"
IMG=public.ecr.aws/aws-cli/aws-cli:latest
k() { kubectl --context "$CTX" -n "$NS" "$@"; }
k delete pod aws-check --ignore-not-found >/dev/null
k run aws-check --rm -i --restart=Never --image="$IMG" --overrides="$(cat <<JSON
{"spec":{"serviceAccountName":"$SA","containers":[{"name":"aws-check","image":"$IMG","command":["sh","-c"],
"args":["aws sts get-caller-identity --query Arn --output text && aws bedrock-runtime converse --region $REGION --model-id $MODEL --messages '[{\"role\":\"user\",\"content\":[{\"text\":\"ping\"}]}]' --inference-config '{\"maxTokens\":5}' --query output.message.content[0].text --output text"]}]}}
JSON
)" && echo "OK: pod role can invoke $MODEL on Bedrock via IRSA"
