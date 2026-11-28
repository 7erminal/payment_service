// Package middleware implements gateway tracing for inbound requests:
// header sanitisation, context propagation, response headers, panic
// recovery with JSON errors and a single structured access-log line per
// request.
//
// It wraps the whole beego handler via beego.RunWithMiddleWares so it also
// covers panics, early error responses (404/405/413), CORS preflight and
// static files — matching the gateway contract (X-Session-Id, X-Trace-Id,
// X-Request-Id).
package middleware

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"runtime/debug"
	"time"

	"payment_service/logging"
	"payment_service/trace"

	beego "github.com/beego/beego/v2/server/web"
	beecontext "github.com/beego/beego/v2/server/web/context"
)

// reqState is the per-request, middleware-owned bag used for the access
// log. The tracing IDs themselves live in the pinned trace package
// (trace.WithIDs); business_code/outcome are set by helpers where error
// responses are built, without parsing bodies.
type reqState struct {
	RoutePattern string
	BusinessCode string
	Outcome      string
	Panic        bool
}

type reqStateKey struct{}

func withReqState(ctx context.Context, rs *reqState) context.Context {
	return context.WithValue(ctx, reqStateKey{}, rs)
}

func reqStateFrom(ctx context.Context) *reqState {
	if ctx == nil {
		return nil
	}
	rs, _ := ctx.Value(reqStateKey{}).(*reqState)
	return rs
}

// SetBusinessCode records the business operation code for the current
// request's access line (e.g. "PAYMENT_CREATE"). First write wins.
func SetBusinessCode(ctx context.Context, code string) {
	if rs := reqStateFrom(ctx); rs != nil && rs.BusinessCode == "" {
		rs.BusinessCode = code
	}
}

// SetOutcome records the outcome for the current request's access line
// (e.g. "payment_created", "callback_failed"). Last write wins.
func SetOutcome(ctx context.Context, outcome string) {
	if rs := reqStateFrom(ctx); rs != nil {
		rs.Outcome = outcome
	}
}

// Trace is the outer http middleware. It must wrap the beego handler
// (beego.RunWithMiddleWares("", middleware.Trace)) so that it also covers
// panics, early responses (404/405/413), CORS preflight and static files.
func Trace(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()

		// 1. Sanitise the client-supplied IDs (untrusted). Valid IDs are
		// 8-64 chars of [A-Za-z0-9_-]; anything else is discarded and the
		// raw value is never logged.
		ids := trace.IDs{}
		ids.SessionID = trace.SanitizeHeader(trace.HeaderSessionID, r.Header.Get(trace.HeaderSessionID))
		ids.TraceID = trace.SanitizeHeader(trace.HeaderTraceID, r.Header.Get(trace.HeaderTraceID))
		ids.RequestID = trace.SanitizeHeader(trace.HeaderRequestID, r.Header.Get(trace.HeaderRequestID))
		// Missing request ID -> generate one (UUID v4); missing/invalid
		// trace ID -> use the request ID. Direct calls without headers
		// (health checks) keep working.
		if ids.RequestID == "" {
			ids.RequestID = trace.NewID()
		}
		if ids.TraceID == "" {
			ids.TraceID = ids.RequestID
		}

		ctx := trace.WithIDs(r.Context(), ids)
		rs := &reqState{}
		ctx = withReqState(ctx, rs)
		r = r.WithContext(ctx)

		// Strip the raw headers after validation so no handler can read
		// unsanitised values.
		r.Header.Del(trace.HeaderSessionID)
		r.Header.Del(trace.HeaderTraceID)
		r.Header.Del(trace.HeaderRequestID)

		rec := &recordingResponseWriter{ResponseWriter: w}
		// Response headers are set before any write so they are present on
		// success, error, early responses (404/405) and panics alike.
		rec.Header().Set(trace.HeaderRequestID, ids.RequestID)
		rec.Header().Set(trace.HeaderTraceID, ids.TraceID)

		defer func() {
			pr := recover()
			if pr != nil && pr != http.ErrAbortHandler && pr != beego.ErrAbort {
				rs.Panic = true
				log := logging.For(r.Context())
				// The stack goes to the log only — never to the client.
				if rec.wroteHeader {
					// Panic after the response started: log it, do not
					// replace the committed response.
					log.Error("panic recovered after response started",
						"error", fmt.Sprint(pr),
						"stack", string(debug.Stack()),
						"method", r.Method,
						"path", r.URL.Path,
					)
				} else {
					log.Error("panic recovered",
						"error", fmt.Sprint(pr),
						"stack", string(debug.Stack()),
						"method", r.Method,
						"path", r.URL.Path,
					)
					WriteError(rec, http.StatusInternalServerError,
						"internal_error", "internal server error", ids.RequestID)
				}
			}
			// pr == beego.ErrAbort (StopRun/Abort) is an intentional abort:
			// legacy behaviour is silence, so no panic log and no error body.
			emitAccessLine(r, rec, rs, time.Since(start))
		}()

		next.ServeHTTP(rec, r)
	})
}

// RoutePattern is a beego BeforeExec filter that records the matched route
// pattern so the access-log line can include it. Register with:
//
//	beego.InsertFilter("*", beego.BeforeExec, middleware.RoutePattern())
//
// When no route matched (404/405) the filter does not run and the access
// line logs route "unmatched".
func RoutePattern() beego.FilterFunc {
	return func(ctx *beecontext.Context) {
		if pattern, ok := ctx.Input.GetData("RouterPattern").(string); ok && pattern != "" {
			if rs := reqStateFrom(ctx.Request.Context()); rs != nil {
				rs.RoutePattern = pattern
			}
		}
	}
}

// RespondError writes a JSON error envelope that always carries the
// request_id from the current request context:
//
//	{"error": {"code": "...", "message": "...", "request_id": "..."}}
//
// It does not change existing response envelopes; use it for new error
// paths. Business code/outcome for the access line can be recorded with
// SetOutcome(ctx, ...).
func RespondError(c *beego.Controller, status int, code, message string) {
	ctx := c.Ctx.Request.Context()
	requestID := trace.FromContext(ctx).RequestID
	c.Ctx.Output.SetStatus(status)
	c.Data["json"] = trace.StandardError(code, message, requestID)
	c.ServeJSON()
}

// WriteError writes the JSON error envelope to an http.ResponseWriter. Used
// by the panic recovery path.
func WriteError(w http.ResponseWriter, status int, code, message, requestID string) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(trace.StandardError(code, message, requestID))
}

func emitAccessLine(r *http.Request, rec *recordingResponseWriter, rs *reqState, d time.Duration) {
	route := rs.RoutePattern
	if route == "" {
		route = "unmatched"
	}
	logging.Access(r.Context(), "http_request",
		slog.String("method", r.Method),
		slog.String("path", r.URL.Path), // path only; query-string values are never logged
		slog.String("route", route),
		slog.Int("status", rec.Status()),
		slog.Float64("duration_ms", float64(d.Microseconds())/1000.0),
		slog.Int("bytes", int(rec.bytes)),
		slog.String("business_code", rs.BusinessCode),
		slog.String("outcome", rs.Outcome),
		slog.Bool("panic", rs.Panic),
	)
}

// recordingResponseWriter records the status code and response size for the
// access log while delegating to the real writer.
type recordingResponseWriter struct {
	http.ResponseWriter
	status      int
	bytes       int64
	wroteHeader bool
}

// Status returns the recorded status code, defaulting to 200 like net/http.
func (w *recordingResponseWriter) Status() int {
	if !w.wroteHeader || w.status == 0 {
		return http.StatusOK
	}
	return w.status
}

func (w *recordingResponseWriter) WriteHeader(code int) {
	if !w.wroteHeader {
		w.status = code
		w.wroteHeader = true
	}
	w.ResponseWriter.WriteHeader(code)
}

func (w *recordingResponseWriter) Write(b []byte) (int, error) {
	if !w.wroteHeader {
		w.wroteHeader = true
	}
	n, err := w.ResponseWriter.Write(b)
	w.bytes += int64(n)
	return n, err
}

func (w *recordingResponseWriter) Flush() {
	if f, ok := w.ResponseWriter.(http.Flusher); ok {
		f.Flush()
	}
}

func (w *recordingResponseWriter) Hijack() (net.Conn, *bufio.ReadWriter, error) {
	h, ok := w.ResponseWriter.(http.Hijacker)
	if !ok {
		return nil, nil, fmt.Errorf("recordingResponseWriter: underlying writer does not support Hijack")
	}
	return h.Hijack()
}
