-- Run history: one row per Kelos TaskRecord, copied before the record expires.
CREATE TABLE IF NOT EXISTS task_runs (
  uid           text PRIMARY KEY,
  namespace     text NOT NULL,
  task          text,
  spawner       text,
  issue_number  integer,
  phase         text,
  model         text,
  input_tokens  bigint,
  output_tokens bigint,
  cost_usd      numeric(12, 6),
  started_at    timestamptz,
  completed_at  timestamptz,
  collected_at  timestamptz NOT NULL DEFAULT now(),
  raw           jsonb NOT NULL
);
CREATE INDEX IF NOT EXISTS task_runs_issue_idx ON task_runs (issue_number);
CREATE INDEX IF NOT EXISTS task_runs_completed_idx ON task_runs (completed_at);
