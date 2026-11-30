package gatewaylog

import (
	"encoding/json"
	"log/slog"
	"strings"
	"testing"

	"payment_service/logging"

	"github.com/beego/beego/v2/core/logs"
)

// The adapter must log ONLY the level and file:line of legacy logs.* calls —
// never the message text or args (they may embed PII or secrets).
func TestAdapterLogsOnlyLevelAndFileLine(t *testing.T) {
	var buf strings.Builder
	logging.InitWithWriter(&buf)

	a := &SlogJSONAdapter{}
	lm := &logs.LogMsg{
		Level:      logs.LevelInfo,
		Msg:        "Request received {\"CustomerMsisdn\":\"+233201234567\",\"Amount\":10.5}",
		FilePath:   "controllers/payments.go",
		LineNumber: 73,
	}
	if err := a.WriteMsg(lm); err != nil {
		t.Fatalf("WriteMsg: %v", err)
	}

	line := strings.TrimSpace(buf.String())
	var rec map[string]any
	if err := json.Unmarshal([]byte(line), &rec); err != nil {
		t.Fatalf("output is not valid JSON: %v\n%s", err, line)
	}
	if rec["level"] != "INFO" {
		t.Fatalf("level = %v, want INFO", rec["level"])
	}
	if rec["file"] != "controllers/payments.go:73" {
		t.Fatalf("file = %v, want controllers/payments.go:73", rec["file"])
	}
	if !strings.Contains(line, "beego_log") {
		t.Fatalf("record marker missing: %s", line)
	}
	// Message text and any values must NOT appear.
	for _, forbidden := range []string{"CustomerMsisdn", "+233201234567", "Amount", "10.5", "Request received"} {
		if strings.Contains(line, forbidden) {
			t.Fatalf("output must not contain message text %q: %s", forbidden, line)
		}
	}
}

func TestAdapterLevelMapping(t *testing.T) {
	cases := []struct {
		beego int
		want  slog.Level
	}{
		{logs.LevelError, slog.LevelError},
		{logs.LevelCritical, slog.LevelError},
		{logs.LevelWarning, slog.LevelWarn},
		{logs.LevelInformational, slog.LevelInfo},
		{logs.LevelInfo, slog.LevelInfo},
		{logs.LevelDebug, slog.LevelDebug},
		{logs.LevelTrace, slog.LevelDebug},
	}
	for _, c := range cases {
		if got := mapLevel(c.beego); got != c.want {
			t.Fatalf("mapLevel(%d) = %v, want %v", c.beego, got, c.want)
		}
	}
}

func TestAdapterHandlesEmptyLocation(t *testing.T) {
	var buf strings.Builder
	logging.InitWithWriter(&buf)

	a := &SlogJSONAdapter{}
	if err := a.WriteMsg(&logs.LogMsg{Level: logs.LevelError, Msg: "boom"}); err != nil {
		t.Fatalf("WriteMsg: %v", err)
	}
	line := strings.TrimSpace(buf.String())
	if !strings.Contains(line, `"level":"ERROR"`) {
		t.Fatalf("missing error level: %s", line)
	}
	if strings.Contains(line, "boom") {
		t.Fatalf("message text leaked: %s", line)
	}
}
