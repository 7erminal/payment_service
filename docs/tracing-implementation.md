# Tracing implementation: review before deployment

This is an **unverified work in progress**, not a deployable release. The
checkout already lacks `models/toModels` and model symbols including
`GetCorporateinfoById`, `GetApplication_propertyByCode`, `GetOperatorByName`,
`GetUsersById`, `GetCurrenciesById` and `GetBranchesById`. Restore the actual
source for those dependencies; stubs are not safe for payment flows. No Go
compiler or Docker is available in the execution environment, so none of the Go
tests or build have been run.

The shared module is copied byte-for-byte from the gateway repository at commit
`a79a370ee178066e3f5a163ce69f0813cb6b249c`. Go and the Docker builder remain at
1.22; CI's setup action now requests 1.22, but the workflow builds on a remote
host, whose Go installation must be checked separately.

## Scope and limitations

* Request IDs are validated and propagated from the outer handler to the
  outbound client and to context-aware ORM operations on payment, payment
  history, request and status paths used by payment and callback flows. Other
  models and their legacy public entrypoints still use background ORM calls.
  Beego 2.2.1 provides InsertWithCtx, ReadWithCtx, UpdateWithCtx, DeleteWithCtx,
  CountWithCtx, AllWithCtx and OneWithCtx; QueryTableWithCtx itself ignores its
  context, so the terminal operation is given the request context instead.
* Internal destination allowlist uses the configured customer and system origins;
  Hubtel origins take precedence and are denied. Non-allowlisted redirects lose
  the three headers. Review these configuration values as a trust boundary.
* The original Beego messages are suppressed by the adapter rather than emitted
  because they contain bodies, credentials and other personal data. Their
  request contexts are unavailable to the adapter. They are replaced with a
  generic message with blank IDs; migrate these call sites individually if the
  associated diagnostics are required. Legacy `logs.*` call sites remain in:
  `controllers/callback.go`, `controllers/expense_records.go`,
  `controllers/functions/third_party_processor.go`,
  `controllers/payment_categories.go`, `controllers/payment_methods.go`,
  `controllers/payments.go`, `controllers/request_money.go`, and model files
  `expense_records.go`, `networks.go`, `payment_categories.go`,
  `payment_history.go`, `payment_methods.go`, `payment_types.go`, `payments.go`,
  `request.go`, `services.go`, `status.go`, `status_codes.go`, `transactions.go`.
  The adapter includes blank IDs for these messages, not actual request IDs.
  Startup/third-party framework output also needs an end-to-end stdout audit.
* SQL debug is deliberately disabled in all environments to prevent SQL values
  from reaching logs, and `ORM_DEBUG=true` is ignored, including in production.
* Unmatched/early request paths and dynamic path values are not logged; the
  access `path` uses a matched route template when available. A panic after a
  response has already been committed cannot change its HTTP status or body.
* Legacy DTO definitions are unchanged. Outbound transport failures now return
  errors rather than dereferencing a nil response, potentially changing those
  failure responses; callers must regression-test them before release.
* CORS configuration is unchanged. It names browser origins, but this repository
  does not establish whether any browser actually calls this service directly.
  Browser clients cannot set these new headers or read echoed IDs cross-origin
  with the existing CORS configuration. Confirm real client topology separately.
* No queue implementation was found.

## Migration proposal

`proposals/observability_columns.sql` is manual review material only, outside
the auto-run migrations directory. It modifies payments and payment_history only.
No ORM fields, database writes, indexes, keys or idempotency behavior are added.

## Existing logging and potential exposure

The previous code configured `../logs/payment_service.log` in `main.go`; no
script or config file in this checkout references that path. There may be
external PM2, deployment or log-shipper configuration not present here.
Previous code could log sensitive information: `api/client.go` enabled httplib
request dumping and logged outbound URLs and bodies, which could include
Authorization headers, Hubtel/customer data and query values;
`controllers/functions/api_caller.go` logged AuthKey, customer phone details,
Hubtel requests and responses; `controllers/functions/micro_service_caller.go`
logged request and customer/user response data; `controllers/callback.go`
logged callback bodies and responses; `controllers/payments.go` and
`controllers/expense_records.go` logged requests/records; ORM debug in `main.go`
was enabled, potentially logging SQL values. This is a source-code assessment,
not confirmation of today's actual runtime records: no production logs were
accessed. Follow incident/retention procedures if that output was collected.

## Verification commands (not executed here)

After restoring missing model sources and using Go 1.22 or newer:

```
gofmt -w main.go api controllers models middleware servicelog
go test ./go-common/trace ./middleware ./api ./servicelog
go test ./...
go build ./...
docker build -t payment-service-tracing .
```

Run integration tests with a disposable database and fake customer/system/Hubtel
servers for valid/invalid IDs, callbacks, cancellation, redirects, legacy DTO
byte comparison, panic/early-response behavior, and logs at every configured
level. Review deployment/PM2 log collection and direct-browser clients before
rolling out.

Illustrative access record (not actual runtime output):

```
{"level":"INFO","msg":"access","service":"payment_service","session_id":"session_123","trace_id":"trace_123","request_id":"request_123","method":"POST","path":"/v1/payments/","matched_route":"/v1/payments/","status":200,"duration_ms":12,"bytes":128,"panic":false}
```
