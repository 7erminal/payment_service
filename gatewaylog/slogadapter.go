package gatewaylog

import (
	"context"
	"log/slog"
	"strconv"

	"github.com/beego/beego/v2/core/logs"
)

// SlogJSONAdapter adapts Beego's logs package to the slog JSON handler so
// that existing, un-migrated `logs.*` call sites keep working after the
// switch to stdout JSON logging.
//
// Per decision, the adapter logs ONLY the level and file:line — never the
// message text or args. Legacy call sites embed request bodies, third-party
// payloads, phone numbers and keys, so the text must not reach the output.
// Migrated code should use payment_service/logging (logging.For(ctx))
// instead, which carries trace IDs.
type SlogJSONAdapter struct{}

func (a *SlogJSONAdapter) Init(config string) error { return nil }
func (a *SlogJSONAdapter) Destroy()                 {}
func (a *SlogJSONAdapter) Flush()                   {}

// SetFormatter is part of the beego v2.2.1 logs.Logger interface. Beego's
// text formatters do not apply here; the record is re-emitted via slog.
func (a *SlogJSONAdapter) SetFormatter(f logs.LogFormatter) {}

// WriteMsg receives the already-assembled Beego log message and re-emits it
// via the slog default logger with level and location only.
func (a *SlogJSONAdapter) WriteMsg(lm *logs.LogMsg) error {
	// The message text (lm.Msg) and args (lm.Args) are deliberately dropped.
	slog.Log(context.Background(), mapLevel(lm.Level), "beego_log",
		slog.String("file", location(lm)),
	)
	return nil
}

func location(lm *logs.LogMsg) string {
	if lm == nil || lm.FilePath == "" {
		return ""
	}
	return lm.FilePath + ":" + strconv.Itoa(lm.LineNumber)
}

func mapLevel(level int) slog.Level {
	switch level {
	case logs.LevelEmergency, logs.LevelAlert, logs.LevelCritical, logs.LevelError:
		return slog.LevelError
	case logs.LevelWarning:
		return slog.LevelWarn
	case logs.LevelNotice, logs.LevelInfo, logs.LevelInformational:
		return slog.LevelInfo
	case logs.LevelDebug, logs.LevelTrace:
		return slog.LevelDebug
	default:
		return slog.LevelInfo
	}
}

// Ensure the adapter satisfies the Beego v2.2.1 logs.Logger interface.
var _ logs.Logger = (*SlogJSONAdapter)(nil)
