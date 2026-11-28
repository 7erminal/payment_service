-- ============================================================================
-- PROPOSED migration — observability trace columns (NOT applied, NOT wired
-- into the app). Standalone file, deliberately OUTSIDE database/migrations/
-- so no auto-run/bee migration tooling picks it up.
--
-- Purpose: correlation with logs only. These columns are observability data;
-- they are never used for authentication, authorization, routing, or as
-- keys. No indexes, no key changes, no idempotency handling.
--
-- Naming: `observability_request_id` — NOT `request_id` — because
-- `payments.request_id` already exists as an FK to `requests.request_id`.
--
-- Scope (decision): `payments` and `payment_history` only.
--   * `requests`   — excluded (decision): it is a request-log table; the
--                    `payments` row already links to it via request_id.
--   * `expense_records` — excluded, with my view below.
--
-- Column length VARCHAR(64) matches the validated ID format (8-64 chars of
-- [A-Za-z0-9_-]); session_id may be NULL when the gateway did not send one.
-- ============================================================================

-- ---------------------------------------------------------------------------
-- 0. Preflight: engine, version, size, lock expectations
-- ---------------------------------------------------------------------------
-- Engine and MySQL version (ADD COLUMN locking differs sharply):
--   MySQL >= 8.0.29: ADD COLUMN with ALGORITHM=INSTANT below is
--     metadata-only (milliseconds, no table rebuild).
--   MySQL 8.0.12-8.0.28: INSTANT works for ADD COLUMN at the END of the
--     table (as written here).
--   MySQL 5.7: INPLACE rebuild — copies the table, allows concurrent DML
--     but takes time and disk on large tables; brief metadata locks.
SELECT VERSION() AS mysql_version;

SELECT TABLE_NAME, ENGINE, TABLE_ROWS,
       ROUND(DATA_LENGTH/1024/1024, 1) AS data_mb,
       ROUND(INDEX_LENGTH/1024/1024, 1) AS index_mb,
       ROUND((DATA_LENGTH+INDEX_LENGTH)/1024/1024, 1) AS total_mb
FROM information_schema.TABLES
WHERE TABLE_SCHEMA = DATABASE()
  AND TABLE_NAME IN ('payments', 'payment_history');

-- Row counts (authoritative, unlike the estimate in TABLE_ROWS):
SELECT COUNT(*) AS payments_rows       FROM `payments`;
SELECT COUNT(*) AS payment_history_rows FROM `payment_history`;

-- Lock risk summary:
--   * payments: usually the larger table. On MySQL 8.0 the INSTANT add is
--     negligible. On 5.7 expect an INPLACE rebuild proportional to size
--     (measure with the query above) — schedule in a low-traffic window or
--     use gh-ost/pt-online-schema-change if the table is large (>~10 GB or
--     replication lag matters).
--   * payment_history: grows fastest; same rules, usually the bigger of the
--     two over time.
--   * Both statements hold a brief exclusive metadata lock at start/end;
--     long-running transactions on these tables can delay it. Check
--     information_schema.INNODB_TRX before applying.

-- ---------------------------------------------------------------------------
-- 1. Apply order: payments first, then payment_history (parent then child).
--    Nothing in the app writes these columns in this change (logging only),
--    so the order is only for reviewability.
-- ---------------------------------------------------------------------------

ALTER TABLE `payments`
    ADD COLUMN `observability_request_id` VARCHAR(64) NULL DEFAULT NULL,
    ADD COLUMN `trace_id`                 VARCHAR(64) NULL DEFAULT NULL,
    ADD COLUMN `session_id`               VARCHAR(64) NULL DEFAULT NULL,
    ALGORITHM=INPLACE, LOCK=NONE;

ALTER TABLE `payment_history`
    ADD COLUMN `observability_request_id` VARCHAR(64) NULL DEFAULT NULL,
    ADD COLUMN `trace_id`                 VARCHAR(64) NULL DEFAULT NULL,
    ADD COLUMN `session_id`               VARCHAR(64) NULL DEFAULT NULL,
    ALGORITHM=INPLACE, LOCK=NONE;

-- On MySQL 8.0.12+ you may tighten to ALGORITHM=INSTANT (verify with
-- EXPLAIN ALTER TABLE first). On MySQL 5.7 the INPLACE/LOCK=NONE form above
-- is the right shape.

-- ---------------------------------------------------------------------------
-- 2. Semantics: "created by" vs "last modified by"
-- ---------------------------------------------------------------------------
-- * The columns record WHO/WHICH TRACE CREATED the row: values are written
--   once, at INSERT time, by the request that created the row (to be wired
--   up in a later, separately-approved change — this change does NOT write
--   them).
-- * They are NEVER updated afterwards: for a `payments` row that is later
--   modified by callbacks, the "last modified by" correlation remains in
--   the logs (request_id of the modifying request), not in the row.
--   payment_history is append-only per status change, so each row naturally
--   carries the trace that produced that status.
-- * NULL = row predates this feature, or the call had no tracing context.

-- ---------------------------------------------------------------------------
-- 3. expense_records — my view: do NOT add the columns now
-- ---------------------------------------------------------------------------
-- Reasons: (a) the expense flow is simple authenticated CRUD without
-- third-party money movement — log correlation (already carrying
-- session/trace/request IDs) is sufficient for tracing; (b) rows are created
-- by staff-initiated requests where the audit need is low; (c) keeping the
-- columns off avoids a third ALTER for no demonstrated need. If you later
-- need per-row traceability for specific dispute rows (decision: investigate
-- specific rows), the identical ALTER applies cleanly:
--
-- ALTER TABLE `expense_records`
--     ADD COLUMN `observability_request_id` VARCHAR(64) NULL DEFAULT NULL,
--     ADD COLUMN `trace_id`                 VARCHAR(64) NULL DEFAULT NULL,
--     ADD COLUMN `session_id`               VARCHAR(64) NULL DEFAULT NULL,
--     ALGORITHM=INPLACE, LOCK=NONE;

-- ---------------------------------------------------------------------------
-- 4. Rollback (reversible; columns are nullable and unused by the app)
-- ---------------------------------------------------------------------------
-- ALTER TABLE `payments`         DROP COLUMN `observability_request_id`,
--                                DROP COLUMN `trace_id`, DROP COLUMN `session_id`;
-- ALTER TABLE `payment_history`  DROP COLUMN `observability_request_id`,
--                                DROP COLUMN `trace_id`, DROP COLUMN `session_id`;
