# Observability change — summary

Branch `arena/4daa3344-payment-service` (from `3d2b885`). Commits: `9e7e565`
(implementation), `1de5644` (CI go-version 1.20 → 1.22, separate commit as
agreed; test step still disabled).

## What the service does now

- **Inbound**: `middleware.Trace` (outermost, via `beego.RunWithMiddleWares`)
  sanitises `X-Session-Id` / `X-Trace-Id` / `X-Request-Id` (8–64 chars of
  `[A-Za-z0-9_-]`; anything else discarded and never logged), stores them in
  the request context, sets `X-Request-Id` + `X-Trace-Id` on every response,
  and emits exactly one access-log line per request — including panics,
  early 404/405, CORS preflight and static files. Missing request id →
  generated UUID; missing trace id → the request id. Headerless direct calls
  (health checks, Hubtel callbacks) keep working.
- **Panic handling**: beego's `RecoverFunc` is nil; the middleware recovers.
  Client gets `500 {"error":{"code":"internal_error","message":"internal
  server error","request_id":"…"}}`; the stack is logged server-side only.
  A panic after the response started is logged but never replaces the
  committed response. `StopRun`/`Abort` (`ErrAbort`) behave exactly as
  before (no panic log, no error body).
- **Logging**: `log/slog` JSON on **stdout only** (file writer removed).
  Every migrated line carries `service`, `session_id`, `trace_id`,
  `request_id` plus business IDs (`payment_id`, `transaction_id`,
  `reference_number`, `provider_reference`). `LOG_LEVEL` (or the `loglevel`
  conf key) filters app lines; the access line is never filtered.
  Un-migrated `logs.*` call sites flow through `gatewaylog.SlogJSONAdapter`,
  which emits **level + file:line only** — never the message text.
- **Context propagation**: DB reads use the request context with a 10s
  timeout (`ReadDBCtx`); DB writes are detached (`context.WithoutCancel`) with
  a 15s timeout (`WriteDBCtx`); payment initiation/confirmation outbound
  calls are detached with a bounded timeout (default 60s,
  `PAYMENT_HTTP_TIMEOUT_SECONDS`) via `OutboundCallCtx`. Retry/idempotency
  behaviour unchanged. Known beego limitation: `orm.RawWithCtx` ignores its
  ctx (no `Raw` call sites exist in the migrated flows anyway).
- **Outbound forwarding**: `api.SendRequestWithContext` forwards the SAME
  three IDs only to hosts on `INTERNAL_TRACE_HOSTS` (comma-separated
  `host` or `host:port`; bare host matches any port). No new request ids are
  minted. `SendRequest()` (context-less) is kept as a fallback and forwards
  nothing.

## Sample log output (FAKE data)

```json
{"time":"2026-11-28T10:15:02.113Z","level":"INFO","msg":"http_request","service":"payment_service","session_id":"sess_1a2b3c4d","trace_id":"trace_9f86d081","request_id":"req_2c26b46b","method":"POST","path":"/v1/payments/momo/","route":"/v1/payments/momo/","status":200,"duration_ms":42.7,"bytes":356,"business_code":"PAYMENT_SEND_MOMO","outcome":"send_money_success","panic":false}
{"time":"2026-11-28T10:15:02.091Z","level":"INFO","msg":"Payment added successfully","service":"payment_service","session_id":"sess_1a2b3c4d","trace_id":"trace_9f86d081","request_id":"req_2c26b46b","payment_id":"1042","transaction_id":"TXN-FAKE-0001"}
{"time":"2026-11-28T10:15:03.512Z","level":"INFO","msg":"Outbound request","service":"payment_service","session_id":"sess_1a2b3c4d","trace_id":"trace_9f86d081","request_id":"req_2c26b46b","method":"POST","host":"smp.hubtel.com"}
{"time":"2026-11-28T10:15:03.860Z","level":"INFO","msg":"Callback processed","service":"payment_service","session_id":"","trace_id":"cb_gen_fake_trace","request_id":"cb_gen_fake_req","payment_id":"1042","transaction_id":"TXN-FAKE-0001"}
{"time":"2026-11-28T10:15:04.001Z","level":"ERROR","msg":"panic recovered","service":"payment_service","session_id":"sess_1a2b3c4d","trace_id":"trace_9f86d081","request_id":"req_2c26b46b","error":"boom","stack":"goroutine 1 [running]:… (stack in log only)","method":"GET","path":"/v1/payments/1042"}
{"time":"2026-11-28T10:15:05.010Z","level":"INFO","msg":"beego_log","level":"INFO","file":"controllers/expense_records.go:743"}
```

Notes: headerless callback line has `session_id:""` and generated ids; the
legacy-adapter line (`beego_log`) carries only level + file:line by design.

## What is logged today (post-change)

- Access line per request: method, path (no query), matched route or
  `unmatched`, status, duration_ms, bytes, business_code, outcome, panic,
  plus the four always-on keys.
- Migrated flows (`payments.go` Post/SendMoneyViaMomo/NameInquiry,
  `request_money.go`, `callback.go`, `controllers/functions/*`): only
  business IDs, response codes and error strings. Callback payloads are
  never logged (marshalled to DB only). The Hubtel name-inquiry URL (which
  carries the msisdn) is never logged — the api client logs host only.
- Legacy `logs.*` sites: level + file:line, message suppressed.
- Never logged anywhere: Authorization headers, auth keys, bodies, query
  values, phone numbers, emails. `docs/sensitive_logging_report.md` records
  exactly what WAS logged before (locations only) — all of it removed or
  suppressed.

## Remaining non-migrated `logs.*` call sites (flow through the adapter; message text suppressed)

| File | Active sites | Content if ever promoted |
| --- | --- | --- |
| controllers/payments.go | 15 | UploadPaymentProof file metadata (name/size/path) :482–508; GetOneWithTransactionReference reference :557; GetPaymentHistory struct dump :591 + history/customer/user errors :611–631; expenses errors :743,:843 |
| controllers/expense_records.go | 17 | expense CRUD errors/query info |
| controllers/payment_methods.go | 7 | payment-method CRUD errors |
| controllers/payment_categories.go | 1 | fetch error |
| models/payments.go | 5 | query-builder internals ("Condition set", qs) |
| models/expense_records.go | 5 | query-builder internals |
| models/transactions.go | 4 | query-builder internals + count |
| models/customers.go | 1 | query map |
| models/currencies.go | 1 | currency struct |

(Plus 4 commented-out sites in callback.go/payments.go — inert.)

## Outbound host classification

| Host | From | Class | Trace IDs |
| --- | --- | --- | --- |
| customerBaseUrl (e.g. `http://localhost:8083`) | conf/app.conf | internal service | only when listed in `INTERNAL_TRACE_HOSTS` |
| hubtelReceiveBaseUrl (`rmp.hubtel.com`) | conf/app.conf | third party | never |
| hubtelSendBaseUrl (`smp.hubtel.com`) | conf/app.conf | third party | never |
| hubtelNameInquiryBaseUrl (`rnv.hubtel.com`) | conf/app.conf | third party | never |

Every outbound call now goes through `SendRequestWithContext` (ctx-less
`SendRequest` call sites eliminated; it remains only as a compat fallback).

## Imports added (for `go mod tidy`)

- `github.com/google/uuid` (v1.6.0 upstream-pinned; sole new module — the
  pinned `trace` package imports it, as upstream does)
- stdlib only otherwise: `log/slog`, `context` (WithoutCancel), `net/url`,
  `runtime/debug`, `sync`. Beego deps unchanged (v2.2.1 + astaxie v1.12.3).
- `go.mod`/`go.sum` intentionally untouched — run `go mod tidy`.

## Commands actually run (in this sandbox)

- Static verification only — **no Go toolchain** (per agreement, none
  installed): cross-checked every `models.*`, `functions.*`,
  `logging.*`, `middleware.*`, `trace.*`, `helpers.*` reference against
  actual definitions; verified beego v2.2.1 / astaxie v1.12.3 internals via
  the GitHub API (RecoverFunc nil-check at router.go:1023, `logs.Register`
  factory signature, Logger interface incl. SetFormatter, LogMsg fields,
  level constants, TestBeegoInit, filter constants, dev access line at
  logs.Debug); brace/paren balance on all edited files; byte-identity of the
  pinned trace copy (sha256 + git blob SHAs match `a79a370e`).
- `git hash-object trace/*.go` — matches pin constants.
- Not run (user runs): `go mod tidy`, `go build ./...`, `go test ./trace/...
  ./logging/... ./gatewaylog/... ./middleware/... ./api/... ./...`.

## Tests written (not executed here)

- `trace/pin_test.go` — fails if the pinned copy is edited (SHA-256 +
  git-blob-SHA1 vs `a79a370e`); upstream's own `trace/trace_test.go`.
- `logging/logging_test.go` — IDs+service on lines; empty keys without ctx;
  Access not level-filtered; valid JSON.
- `gatewaylog/slogadapter_test.go` — PII in legacy messages never emitted;
  level mapping; empty location.
- `middleware/middleware_test.go` — full beego harness mirroring main.go:
  header valid/missing/10 injection cases; generated-ID fallback; response
  headers on 404; panic dev/prod/after-write (no stack to client, envelope
  request_id matches header); StopRun unchanged; wrapper transparency
  (404/OPTIONS preflight/static/echo/abort compared wrapped-vs-unwrapped);
  access-line fields (route, no query values, business_code/outcome, single
  line, not level-filtered); RespondError request_id; outbound call through
  the stack (Authorization unchanged to third party, no IDs forwarded, no
  secrets/PII in logs).
- `api/client_test.go` — same-ID forwarding to allowlisted host; nothing
  forwarded with empty/different allowlist; host-matching table (incl.
  bare-host-any-port, whitespace, hubtel negative case); deadline honoured;
  fallback sends no headers.

## Open questions / flags

1. **Decision-1 API mismatch**: the pinned go-common/trace does NOT export
   `Sanitize/NewID/Resolve/With/From/SetResponseHeaders/Detached/Forwarder/queue`
   helpers as assumed. Actual API (used instead): `SanitizeHeader`,
   `NewID` (UUID v4), `IsValidID`, `WithIDs/FromContext`, `Logger`,
   `StandardError`, `ApplyToHeader/ApplyToRequest`, `StripInternalHeaders`,
   `Recover`, `ClassifyError`, `AccessLog`, `Configure/ConfigureCapture`.
   ID resolution, response headers, detached contexts and allowlist
   forwarding were implemented locally (middleware/helpers/api) without
   modifying the pinned copy. When `github.com/msys/go-common` becomes
   fetchable, delete `trace/` and switch imports.
2. **Pre-existing nil-status hazard** (preserved, not introduced):
   `controllers/callback.go` — if the status lookup fails, the code still
   updates the payment/history and dereferences `status.StatusId`
   (nil panic). Same flow existed before; left unchanged per
   minimal-change rule.
3. **`logging.For` on GetCustomer/GetUser transport failures**: these now
   return a zero-value DTO + error instead of silently serving an empty
   body (callers log the error; behaviour on success unchanged).
4. **CI**: was already inconsistent (go.mod says 1.22, CI 1.20); bumped to
   1.22 in a separate commit. Servers still need Go ≥ 1.24 per plan
   (slog/WithoutCancel need ≥ 1.21).
5. **pm2**: if the process was started with an explicit `--log-file
   ../logs/payment_service.log`, remove that arg on next restart; capture
   is stdout + pm2-logrotate now (README.md).
6. **`orm.RawWithCtx` ignores ctx** in beego v2.2.1 (verified upstream) —
   noted for any future Raw() usage; none exist today.
7. **`payments.go:591`** (GetPaymentHistory) still logs a payment-history
   struct through the adapter (text suppressed); migrate with the endpoint
   when convenient.
