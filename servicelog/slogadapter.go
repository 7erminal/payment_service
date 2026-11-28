// Package servicelog bridges Beego v2 logs to JSON. Legacy messages are
// suppressed because their arguments can contain credentials, bodies and PII.
package servicelog

import (
	"context"
	"log/slog"

	"github.com/beego/beego/v2/core/logs"
)

type SlogJSONAdapter struct{}

func (*SlogJSONAdapter) Init(string) error              { return nil }
func (*SlogJSONAdapter) Destroy()                       {}
func (*SlogJSONAdapter) Flush()                         {}
func (*SlogJSONAdapter) SetFormatter(logs.LogFormatter) {}
func (*SlogJSONAdapter) WriteMsg(m *logs.LogMsg) error {
	// Do not interpolate or print legacy messages: many contain personal data.
	slog.Log(context.Background(), mapLevel(m.Level), "legacy log suppressed",
		"service", "payment_service", "session_id", "", "trace_id", "", "request_id", "")
	return nil
}
func mapLevel(level int) slog.Level {
	switch {
	case level <= logs.LevelError:
		return slog.LevelError
	case level == logs.LevelWarning:
		return slog.LevelWarn
	case level >= logs.LevelDebug:
		return slog.LevelDebug
	default:
		return slog.LevelInfo
	}
}

var _ logs.Logger = (*SlogJSONAdapter)(nil)
