#!/usr/bin/env bash

set -euo pipefail

namespace=${1:?Usage: apply-session-admin.sh NAMESPACE}

kubectl create serviceaccount kelos-session-admin --namespace "$namespace" \
  --dry-run=client -o yaml | kubectl apply -f -
kubectl create clusterrolebinding kelos-session-admin \
  --clusterrole=cluster-admin \
  --serviceaccount="${namespace}:kelos-session-admin" \
  --dry-run=client -o yaml | kubectl apply -f -
