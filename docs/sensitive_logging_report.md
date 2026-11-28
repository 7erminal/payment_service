# Sensitive-logging report — what this service logged BEFORE the change

Scope of this report: everything that reached logs (file or console) before
the tracing/logging change, with file locations. **No example values are
shown** — this is an inventory, not a sample. After the change:

- migrated call sites log structured fields only (IDs, business codes, outcomes);
- ALL remaining `logs.*` call sites flow through `gatewaylog.SlogJSONAdapter`,
  which emits **level + file:line only** — the message text (and any PII in
  it) no longer reaches the output;
- `orm.Debug` is off by default and refused in `prod`;
- `httplib` request dumping (`Debug(true)`) is removed.

## Highest severity

| Where | What was logged |
| --- | --- |
| `api/client.go:63` — `beegoRequest.Debug(true)` | Enabled astaxie httplib request dumping for **every outbound call**: `httputil.DumpRequest(req, DumpBody=true)` printed the **full outbound request including the `Authorization` header (the Basic auth key sent to Hubtel)** plus the entire JSON body (customer names, phone numbers, emails, amounts) to stderr. Removed. |
| `controllers/functions/api_caller.go:92` — `logs.Info("Auth key is ", ...)` | Logged the **Hubtel authorization key itself**. Removed. |
| `conf/app.conf` (existing condition, unchanged) | Contains live DB credentials (`sqlconn`) and Hubtel authorization keys (`authorizationKey`, `authorizationKeySales`) in the repo. Flagged: move to secrets management. |

## Request/response body dumps (PII: names, phones, emails, accounts, amounts)

| Where | What was logged |
| --- | --- |
| `controllers/payments.go:51-52` | Full payment request DTO (sender/receiver IDs, amount, currency, sender/receiver accounts, reference). |
| `controllers/payments.go:146` | Entire `models.Payments` struct (sender/receiver account strings, phone-adjacent fields, proof URL). |
| `controllers/payments.go:279` | Entire `models.Payments` struct on send-money. |
| `controllers/payments.go:332,393` | Full Hubtel send-money / name-inquiry response objects. |
| `controllers/callback.go:38` | **Raw callback body** (Hubtel payload). |
| `controllers/callback.go:183` | Marshalled callback payload (`Callback response text`). |
| `controllers/callback.go:198` | Marshalled response (`Response: %s`). |
| `controllers/request_money.go:59,114` | `models.Payments` struct; full Hubtel payment-request response. |
| `controllers/functions/api_caller.go:20,30,85,92,98,153` | Phone numbers, network, callback URL, amount, destination, **auth key**, full Hubtel request DTO JSON. |
| `controllers/functions/api_caller.go:64-66,132-134,181-183` | Raw third-party response bodies. |
| `controllers/functions/api_caller.go:74,142,191` | Full parsed Hubtel response structs. |
| `controllers/functions/micro_service_caller.go:27,73` | Get-user / get-customer request JSON (customer IDs). |
| `controllers/functions/micro_service_caller.go:52-54,98-100` | Raw customer-service response bodies (names, emails, phone numbers). |
| `controllers/functions/micro_service_caller.go:62,108` | Full parsed customer/user response structs. |
| `controllers/functions/third_party_processor.go` (via the above) | DTOs passed to the Hubtel functions (name, msisdn, email, amounts). |
| `api/client.go:20,57,61` | Full third-party URL (name-inquiry URL carries the msisdn in its query string), full outbound request body, dumped request object. |
| `controllers/expense_records.go` | File names/paths of uploaded receipts, request details (`logs.Info("Data received is ", file)` etc.). |
| `controllers/payment_methods.go`, `controllers/payment_categories.go` | Query/filter values (search terms). |
| `models/payments.go:44-46,60-61` (`GetPaymentCount`) | Search/filter values passed by clients (`Adding or statement`, `Modified query is k and v`). |
| `models/customers.go`, `models/currencies.go`, `models/transactions.go`, `models/expense_records.go` | Query values (`Query is ...`). |
| `tests/default_test.go` | Test log line (test only). |

## Database-level

| Where | What was logged |
| --- | --- |
| `main.go` — `orm.Debug = true` | **Every SQL statement with all parameter values** (phone numbers, account numbers, names) to console. Now gated: off by default, refused in prod, opt-in via `LOG_ORM_DEBUG=true` in non-prod only. |

## Post-change posture

1. Migrated flows (payments Post, send-money, request-money, name-inquiry,
   callback) log: `payment_id`, `transaction_id`, `reference_number`,
   `customer_id`/`user_id` (business IDs), status/outcome codes, and errors —
   with `service`, `session_id`, `trace_id`, `request_id` on every line.
2. Un-migrated `logs.*` call sites (list in the change summary) emit only
   `{"level":..., "file":"path:line"}` — no message text.
3. Nothing logs Authorization headers, bodies, cookies, or query-string
   values anymore. Outbound trace headers are only sent to
   `INTERNAL_TRACE_HOSTS` allowlisted internal services — never to Hubtel.
