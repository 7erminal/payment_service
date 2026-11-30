# payment_service

Payment service for e-commerce, rides app and other apps that require payments.
Beego v2 (Go 1.22), sits behind the API gateway.

## Request tracing & structured logging

The gateway sends `X-Session-Id`, `X-Trace-Id`, `X-Request-Id`. This service
implements the shared tracing contract via a pinned copy of the gateway's
`go-common/trace` package (see `trace/README.md` — commit
`a79a370ee178066e3f5a163ce69f0813cb6b249c`, never edited locally).

- `middleware.Trace` wraps the whole beego handler
  (`beego.RunWithMiddleWares`): sanitises the headers (8–64 chars of
  `[A-Za-z0-9_-]`, anything else discarded and never logged), stores the IDs
  in the request context, sets `X-Request-Id` / `X-Trace-Id` on every
  response, recovers panics and emits exactly one access-log line per
  request (also for panics, 404/405 early responses, CORS preflight and
  static files).
- Missing `X-Request-Id` → generated UUID (`trace.NewID`); missing/invalid
  `X-Trace-Id` → the request ID. Requests without headers (health checks,
  direct calls) keep working.
- Panic → client gets `500 {"error":{"code":"internal_error","message":"internal
  server error","request_id":"..."}}`; the stack is logged server-side only.
- Every application log line carries `service`, `session_id`, `trace_id`,
  `request_id`. Migrated flows log business IDs (`payment_id`,
  `transaction_id`, `reference_number`) on the same lines.
- Un-migrated `logs.*` call sites flow through `gatewaylog` — JSON with
  level + file:line only, never message text.

### Log output: stdout only

JSON lines go to **stdout**. There is no log file anymore
(`../logs/payment_service.log` was removed). Capture and rotation belong to
the process manager:

- **pm2**: capture stdout per app (`pm2 start ... --merge-logs`) and install
  [`pm2-logrotate`](https://github.com/keymetrics/pm2-logrotate) for rotation:
  `pm2 install pm2-logrotate && pm2 set pm2-logrotate:max_size 50M &&
   pm2 set pm2-logrotate:retain 14 && pm2 set pm2-logrotate:compress true`.
- Do **NOT** enable `pm2 --time` or `log_date_format` — pm2 would prepend
  timestamps to each line and corrupt the JSON records.

### Environment / configuration

| Variable | Default | Purpose |
| --- | --- | --- |
| `LOG_LEVEL` | `loglevel` in conf/app.conf, else `info` | Application log level (debug/info/warn/error). Access lines are always emitted. |
| `LOG_ORM_DEBUG` | unset (off) | `true` enables beego ORM SQL debug logs (prints SQL with parameter values — PII). **Refused in prod runmode.** |
| `INTERNAL_TRACE_HOSTS` | empty (forward nothing) | Comma-separated `host` or `host:port` entries of INTERNAL services that may receive the trace headers on outbound calls. Never add third parties (Hubtel etc.). Set it to the customer-management-service host, e.g. `localhost:8083`. |
| `PAYMENT_HTTP_TIMEOUT_SECONDS` | `60` | Bounded timeout for payment initiation/confirmation outbound calls (Hubtel and internal). The call is detached from the request context: a client disconnect does not abort an in-flight payment call. |

### Outbound host classification

| Host (conf/app.conf) | Class | Trace IDs forwarded? |
| --- | --- | --- |
| `customerBaseUrl` (customer management service, `http://localhost:8083`) | internal | Only when listed in `INTERNAL_TRACE_HOSTS` |
| `hubtelReceiveBaseUrl` (`rmp.hubtel.com`) | third party | never |
| `hubtelSendBaseUrl` (`smp.hubtel.com`) | third party | never |
| `hubtelNameInquiryBaseUrl` (`rnv.hubtel.com`) | third party | never |

The SAME request/trace/session IDs are forwarded (no new request IDs are
generated for outbound calls). The DB layer receives the IDs via
`context.Context` (`*WithCtx` ORM methods) — writes use a detached context
with a bounded timeout, reads the request context with a bounded timeout.

### Migration (proposal only — nothing applied)

`docs/proposed_migration_trace_ids.sql` proposes nullable
`observability_request_id` / `trace_id` / `session_id` VARCHAR(64) columns on
`payments` and `payment_history` for observability. Nothing writes these
columns in this change (logging only); no ORM models change; no indexes or
keys.

## Tests

```
go test ./trace/... ./logging/... ./gatewaylog/... ./middleware/... ./api/...
go build ./...
```

No new dependencies beyond `github.com/google/uuid` (already required by the
pinned trace package upstream) — run `go mod tidy` once after pulling.
