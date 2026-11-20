#!/usr/bin/env bash
# Builds the .NET agent image (arm64, for Graviton nodes) and pushes it to ECR.
# Args: ECR_REPO_URL TAG KELOS_BASE_VERSION REGION BUILD_CONTEXT
set -euo pipefail
repo="$1"; tag="$2"; base="$3"; region="$4"; ctx="$5"
registry="${repo%%/*}"
aws ecr get-login-password --region "$region" | docker login --username AWS --password-stdin "$registry"
docker buildx build --platform linux/arm64 --build-arg "KELOS_VERSION=${base}" -t "${repo}:${tag}" --push "$ctx"
echo "pushed ${repo}:${tag}"
