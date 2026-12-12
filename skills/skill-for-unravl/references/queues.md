# Queues and background jobs

**Laravel's decision:** slow work goes into job types pushed to a queue (a database table is the
zero-infrastructure option), a worker runs them (`artisan queue:work`), and failed jobs are retried
a set number of times, then recorded.

Ask first: is the work actually slow or unreliable enough? Sending one email inline usually
isn't. "No" keeps the app smaller.

## Behaviour (database queue)
- Table `jobs (id BIGINT identity, type TEXT, payload JSONB, attempts INT, available_at
  TIMESTAMP(0), reserved_at TIMESTAMP(0) NULL, failed_at TIMESTAMP(0) NULL, error TEXT NULL,
  created_at TIMESTAMP(0))`. (Laravel moves failures to a separate `failed_jobs` table; one table
  with `failed_at` is this skill's simplification.)
- `push(type, payload)` inserts a row. Payloads hold ids, not whole records.
- `queue:work`: loop: in a transaction, reserve the oldest available, unreserved, unfailed job
  with `SELECT ... FOR UPDATE SKIP LOCKED` (as Laravel does on Postgres), so several workers
  never take the same job;
  run it; delete it on success. On error: increment attempts, clear `reserved_at`, back off
  `available_at`; after 3 attempts set `failed_at` and `error`. Sleep 1s when empty. Exit cleanly
  on SIGTERM.
- In a language with cheap concurrency (Go, Rust async, Node), an in-process worker is an option;
  it still reserves with `SKIP LOCKED`, because every instance runs one.

## Escalate when
- Throughput, several workers on several hosts, priorities: Redis/SQS with the language's
  established queue library.

## Tests
- Push inserts; one worker pass runs and deletes; a failing job is retried then marked failed.
