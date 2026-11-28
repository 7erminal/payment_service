// Package middleware provides outer HTTP tracing for payment_service.
package middleware

import (
	"encoding/json"
	"log/slog"
	"net/http"
	"os"
	"runtime/debug"
	"time"

	gctrace "github.com/msys/go-common/trace"
)

type Config struct {
	ServiceName  string
	AccessLogger *slog.Logger
}

type statusRecorder struct {
	http.ResponseWriter
	status, bytes      int
	requestID, traceID string
}

func (s *statusRecorder) WriteHeader(code int) {
	if s.status != 0 {
		return
	}
	s.Header().Set(gctrace.HeaderRequestID, s.requestID)
	s.Header().Set(gctrace.HeaderTraceID, s.traceID)
	s.status = code
	s.ResponseWriter.WriteHeader(code)
}
func (s *statusRecorder) Write(b []byte) (int, error) {
	if s.status == 0 {
		s.WriteHeader(http.StatusOK)
	}
	n, err := s.ResponseWriter.Write(b)
	s.bytes += n
	return n, err
}

func Middleware(next http.Handler, cfg Config) http.Handler {
	if cfg.ServiceName == "" {
		cfg.ServiceName = "payment_service"
	}
	if cfg.AccessLogger == nil {
		cfg.AccessLogger = slog.New(slog.NewJSONHandler(os.Stdout, nil))
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		reqID := gctrace.SanitizeHeader(gctrace.HeaderRequestID, r.Header.Get(gctrace.HeaderRequestID))
		if reqID == "" {
			reqID = gctrace.NewID()
		}
		traceID := gctrace.SanitizeHeader(gctrace.HeaderTraceID, r.Header.Get(gctrace.HeaderTraceID))
		if traceID == "" {
			traceID = reqID
		}
		sessionID := gctrace.SanitizeHeader(gctrace.HeaderSessionID, r.Header.Get(gctrace.HeaderSessionID))
		ctx := gctrace.WithState(gctrace.WithIDs(r.Context(), gctrace.IDs{RequestID: reqID, TraceID: traceID, SessionID: sessionID}), &gctrace.State{Attempt: 1})
		r = r.WithContext(ctx)
		w.Header().Set(gctrace.HeaderRequestID, reqID)
		w.Header().Set(gctrace.HeaderTraceID, traceID)
		rec := &statusRecorder{ResponseWriter: w, requestID: reqID, traceID: traceID}
		st := gctrace.FromState(ctx)
		defer func() {
			if recover() != nil {
				st.Panic = true
				// Never log the panic value; it can contain request data.
				gctrace.Logger(ctx, cfg.ServiceName).Error("panic recovered", "stack", string(debug.Stack()))
				// Once bytes have been sent, HTTP cannot change the status/body.
				if rec.status == 0 {
					rec.Header().Set("Content-Type", "application/json")
					rec.WriteHeader(http.StatusInternalServerError)
					_ = json.NewEncoder(rec).Encode(gctrace.StandardError("internal_error", "internal server error", reqID))
				}
			}
			status := rec.status
			if status == 0 {
				rec.Header().Set(gctrace.HeaderRequestID, reqID)
				rec.Header().Set(gctrace.HeaderTraceID, traceID)
				status = http.StatusOK
			}
			// Use the route template rather than the raw path (which may contain
			// customer identifiers). Unmatched/early requests have no route.
			path := st.MatchedRoute
			if path == "" {
				path = "[unmatched]"
			}
			method := r.Method
			switch method {
			case "GET", "POST", "PUT", "PATCH", "DELETE", "HEAD", "OPTIONS":
			default:
				method = "OTHER"
			}
			// Access records are always emitted even when the application log
			// level is warn/error. This logger is permanently JSON on stdout.
			cfg.AccessLogger.InfoContext(ctx, "access", "service", cfg.ServiceName,
				"session_id", sessionID, "trace_id", traceID, "request_id", reqID,
				"method", method, "path", path, "matched_route", st.MatchedRoute,
				"status", status, "duration_ms", time.Since(start).Milliseconds(), "bytes", rec.bytes,
				"upstream_service", st.UpstreamService, "upstream_status", st.UpstreamStatus,
				"upstream_duration_ms", st.UpstreamDuration.Milliseconds(),
				"outcome", st.Outcome, "error_type", st.ErrorType, "panic", st.Panic)

		}()
		next.ServeHTTP(rec, r)
	})
}
