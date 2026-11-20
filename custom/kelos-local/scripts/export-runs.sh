#!/usr/bin/env bash
# Saves logs + status of finished Tasks to runs/<task>/ and appends usage to runs/usage.csv.
# Idempotent: skips Tasks already exported. Run before Task TTL (24h) deletes the pod logs.
set -euo pipefail
cd "$(dirname "$0")/.."
CTX="${CTX:-kelos}"; NS="${NAMESPACE:-default}"
OUT=runs; mkdir -p "$OUT"
CSV="$OUT/usage.csv"
[[ -f "$CSV" ]] || echo "exported_at,task,phase,start,completion,model,input_tokens,output_tokens,cost_usd,pr,branch" > "$CSV"
k() { kubectl --context "$CTX" -n "$NS" "$@"; }

for t in $(k get tasks -o jsonpath='{range .items[?(@.status.phase=="Succeeded")]}{.metadata.name}{"\n"}{end}{range .items[?(@.status.phase=="Failed")]}{.metadata.name}{"\n"}{end}'); do
  d="$OUT/$t"; [[ -f "$d/task.json" ]] && continue
  mkdir -p "$d"
  k get task "$t" -o json > "$d/task.json"
  kelos --kubeconfig "${KUBECONFIG:-$HOME/.kube/config}" -n "$NS" logs "$t" > "$d/agent.log" 2>&1 || echo "(logs unavailable)" > "$d/agent.log"
  jq -r --arg now "$(date -u +%FT%TZ)" '[$now,.metadata.name,.status.phase,(.status.startTime//""),(.status.completionTime//""),
      (.spec.worker.model//""),(.status.usage.inputTokens//""),(.status.usage.outputTokens//""),(.status.results["cost-usd"]//""),
      (.status.results.pr//""),(.status.results.branch//"")] | @csv' "$d/task.json" >> "$CSV"
  echo "exported $t"
done
echo "usage table: $CSV"
