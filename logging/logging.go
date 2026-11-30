// Package logging provides structured JSON logging via log/slog.
//
// Lines are written to STDOUT ONLY as JSON. There is no file writer: the
// process manager (pm2) owns capture and rotation (see README.md,
// pm2-logrotate). Every application log line carries service, session_id,
// trace_id and request_id. logging.For(ctx) returns a logger pre-loaded
// with the tracing identifiers stored in the request context by
// middleware.Trace.
//
// The per-request access line (logging.Access) is emitted at info level and
// is NOT filtered by LOG_LEVEL.
package logging

import (
	"context"
	"io"
	"log/slog"
	"os"
	"strings"

	"payment_service/trace"

	beego "github.com/beego/beego/v2/server/web"
)

// ServiceName identifies this service in every log line.
const ServiceName = "payment_service"

var (
	baseLogger   *slog.Logger
	accessLogger *slog.Logger
	levelVar     slog.LevelVar
)

// Init configures the application logger: JSON on stdout only. The level
// comes from LOG_LEVEL (debug|info|warn|error), falling back to the
// `loglevel` key in conf/app.conf, then to info.
func Init() {
	levelVar.Set(parseLevel(os.Getenv("LOG_LEVEL"), confLevel()))
	initWithWriter(os.Stdout)
}

// InitWithWriter configures both loggers writing to w. It is the
// programmatic form of Init and is used by tests.
func InitWithWriter(w io.Writer) {
	initWithWriter(w)
}

func initWithWriter(w io.Writer) {
	baseLogger = slog.New(slog.NewJSONHandler(w, &slog.HandlerOptions{Level: &levelVar}))
	// The access line must be emitted regardless of LOG_LEVEL, so it uses
	// its own handler pinned to info.
	accessLogger = slog.New(slog.NewJSONHandler(w, &slog.HandlerOptions{Level: slog.LevelInfo}))
	slog.SetDefault(baseLogger)
}

func ensureInit() {
	if baseLogger == nil {
		Init()
	}
}

// For returns a logger carrying service and the tracing identifiers from
// ctx. It delegates to the pinned trace package so the field names stay
// identical across all services. When ctx has no tracing state the IDs are
// logged as empty strings so every line keeps the same keys.
func For(ctx context.Context) *slog.Logger {
	ensureInit()
	return trace.Logger(ctx, ServiceName)
}

// Access emits the single per-request access line at info level. It is not
// filtered by LOG_LEVEL (decision: one http_request record per request).
func Access(ctx context.Context, msg string, args ...any) {
	ensureInit()
	ids := trace.FromContext(ctx)
	all := make([]any, 0, len(args)+4)
	all = append(all,
		slog.String("service", ServiceName),
		slog.String("session_id", ids.SessionID),
		slog.String("trace_id", ids.TraceID),
		slog.String("request_id", ids.RequestID),
	)
	all = append(all, args...)
	accessLogger.Log(ctx, slog.LevelInfo, msg, all...)
}

// Logger returns the application logger without tracing identifiers (empty
// values) for use outside the request path, e.g. at startup.
func Logger() *slog.Logger {
	ensureInit()
	return baseLogger
}

// SetLevel adjusts the application log level ("debug", "info", "warn",
// "error"). Access lines are unaffected. Used by tests and by operators
// that need to raise the level at runtime.
func SetLevel(level string) {
	levelVar.Set(parseLevel(level))
}

func confLevel() string {
	v, err := beego.AppConfig.String("loglevel")
	if err != nil || v == "" {
		return ""
	}
	return v
}

func parseLevel(values ...string) slog.Level {
	for _, v := range values {
		v = strings.ToLower(strings.TrimSpace(v))
		if v == "" {
			continue
		}
		switch v {
		case "debug":
			return slog.LevelDebug
		case "info":
			return slog.LevelInfo
		case "warn", "warning":
			return slog.LevelWarn
		case "error":
			return slog.LevelError
		}
	}
	return slog.LevelInfo
}
