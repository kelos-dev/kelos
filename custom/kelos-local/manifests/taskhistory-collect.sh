#!/bin/sh
# Copies every TaskRecord in the namespace into Postgres (table task_runs).
# Idempotent: rows are keyed by the TaskRecord UID and refreshed on every run.
set -eu

: "${NAMESPACE:?NAMESPACE is required}"
: "${PGHOST:?PGHOST is required}"
: "${PGPASSWORD:?PGPASSWORD is required}"

records=/tmp/taskrecords.json
kubectl -n "$NAMESPACE" get taskrecords -o json >"$records"
count=$(jq '.items | length' "$records")
echo "Found $count TaskRecords in $NAMESPACE"

psql -v ON_ERROR_STOP=1 -q -f /scripts/taskhistory-schema.sql

# The records are read by psql itself, so their size does not hit argument limits.
psql -v ON_ERROR_STOP=1 -q <<SQL
\set records \`cat $records\`
INSERT INTO task_runs (uid, namespace, task, spawner, issue_number, phase, model,
                       input_tokens, output_tokens, cost_usd, started_at, completed_at, raw)
SELECT
  item #>> '{metadata,uid}',
  item #>> '{metadata,namespace}',
  item #>> '{spec,taskRef,name}',
  item #>> '{metadata,labels,kelos.dev/taskspawner}',
  substring(item #>> '{spec,taskRef,name}' from '-([0-9]+)\$')::integer,
  item #>> '{spec,phase}',
  item #>> '{spec,model}',
  (item #>> '{spec,usage,inputTokens}')::bigint,
  (item #>> '{spec,usage,outputTokens}')::bigint,
  -- costUSD is a Kubernetes quantity such as 202235400n (nano-dollars)
  CASE right(item #>> '{spec,usage,costUSD}', 1)
    WHEN 'n' THEN left(item #>> '{spec,usage,costUSD}', -1)::numeric / 1000000000
    WHEN 'u' THEN left(item #>> '{spec,usage,costUSD}', -1)::numeric / 1000000
    WHEN 'm' THEN left(item #>> '{spec,usage,costUSD}', -1)::numeric / 1000
    ELSE (item #>> '{spec,usage,costUSD}')::numeric
  END,
  (item #>> '{spec,startTime}')::timestamptz,
  (item #>> '{spec,completionTime}')::timestamptz,
  item
FROM jsonb_array_elements((:'records')::jsonb -> 'items') AS item
ON CONFLICT (uid) DO UPDATE SET
  phase = EXCLUDED.phase, model = EXCLUDED.model,
  input_tokens = EXCLUDED.input_tokens, output_tokens = EXCLUDED.output_tokens,
  cost_usd = EXCLUDED.cost_usd, started_at = EXCLUDED.started_at,
  completed_at = EXCLUDED.completed_at, raw = EXCLUDED.raw, collected_at = now();
SQL

psql -v ON_ERROR_STOP=1 -t -A -c "SELECT 'task_runs now holds ' || count(*) || ' rows' FROM task_runs"
