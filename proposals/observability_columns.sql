-- PROPOSAL ONLY. Do not run automatically. Review rollout and rollback first.
-- No ORM changes, writes, indexes, key changes, or idempotency semantics.
-- Existing payments.request_id is a business foreign key and remains untouched.
ALTER TABLE payments
  ADD COLUMN observability_request_id VARCHAR(64) NULL,
  ADD COLUMN trace_id VARCHAR(64) NULL,
  ADD COLUMN session_id VARCHAR(64) NULL;

ALTER TABLE payment_history
  ADD COLUMN observability_request_id VARCHAR(64) NULL,
  ADD COLUMN trace_id VARCHAR(64) NULL,
  ADD COLUMN session_id VARCHAR(64) NULL;
