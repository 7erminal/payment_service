# Pinned copy of `go-common/trace` — DO NOT EDIT LOCALLY

The files in this directory are a **byte-identical, source-pinned copy** of
`go-common/trace` from the API gateway work:

| File            | Source (7erminal/msys_mobilization_gateway @ `a79a370ee178066e3f5a163ce69f0813cb6b249c`) | Git blob SHA                                  | SHA-256                                                        |
| --------------- | ---------------------------------------------------------------------------------------- | --------------------------------------------- | -------------------------------------------------------------- |
| `trace.go`      | `go-common/trace/trace.go`                                                               | `c8725f302bd6676f9500202bb8d09f87b9657236`    | `f0b64d94455e6987b27c5128c297faa3d348881738c156b4d3668e417c19035b` |
| `trace_test.go` | `go-common/trace/trace_test.go`                                                          | `a512aaf31faee39101ae21dfced6933a729d76a8`    | `240d88110b538ee6ab755b580c8dad18a96086bfb6ba4977c21d58a2cfeb2433` |

Rules:

1. **Never edit these files locally.** Any behavior change must be made
   upstream in `msys_mobilization_gateway/go-common`, then re-pinned here by
   replacing the files wholesale and updating the hashes in `pin_test.go`
   and this README in the same commit.
2. `pin_test.go` fails if either file is modified byte-for-byte, so an
   accidental local edit cannot slip through CI.
3. The upstream module is `github.com/msys/go-common` (`go 1.22`, requires
   `github.com/google/uuid v1.6.0`). Because the module path is not
   resolvable yet, we vendor the package under `payment_service/trace`
   instead of importing it. **When `github.com/msys/go-common` is published
   and fetchable, delete this directory and switch imports from
   `payment_service/trace` to `github.com/msys/go-common/trace`.** The API is
   identical, so the change is import lines only.

## API surface actually present in the pinned source

`HeaderSessionID/HeaderTraceID/HeaderRequestID`, `IDs`, `State`,
`WithIDs`/`FromContext`, `WithState`/`FromState`, `NewID` (UUID v4),
`IsValidID`, `SanitizeHeader`, `ApplyToHeader`, `ApplyToRequest`,
`Configure`, `Logger`, `ErrorBody`/`ErrorDetail`/`StandardError`, `Recover`,
`ClassifyError`, `AccessRecord`/`AccessLog`, `StripInternalHeaders`,
outcome constants, `ConfigureCapture`.

Notes for this service:

- No `Resolve`, `SetResponseHeaders`, `Detached`, `Forwarder` or queue
  helpers exist in the pinned source. Their equivalents live outside the
  pinned copy and must never be merged into it: ID resolution and response
  headers are done in `middleware`, the detached/bounded-timeout contexts in
  `helpers`, and the allowlist-gated outbound forwarding in `api` (built on
  `trace.ApplyToHeader`, which forwards the SAME IDs and never mints new
  ones).
- `trace.Recover` is not used: it would answer with code `"internal"`,
  while this service's contract requires `"internal_error"`, and it cannot
  handle panics that occur after the response has started. Panic recovery
  lives in `middleware` and only reuses `trace.StandardError` to build the
  envelope.
- There are no queues, workers or background jobs in this service, so the
  queue-metadata helpers are not needed here.
