package servicelog

import (
	"bytes"
	"log/slog"
	"strings"
	"testing"

	"github.com/beego/beego/v2/core/logs"
)

func TestLegacyMessagesAreNotEmitted(t *testing.T) {
	var out bytes.Buffer
	old := slog.Default()
	defer slog.SetDefault(old)
	slog.SetDefault(slog.New(slog.NewJSONHandler(&out, nil)))
	adapter := &SlogJSONAdapter{}
	_ = adapter.WriteMsg(&logs.LogMsg{Level: logs.LevelInfo, Msg: "Authorization secret", Args: []interface{}{"customer details"}})
	text := out.String()
	if strings.Contains(text, "Authorization") || strings.Contains(text, "customer details") {
		t.Fatal("legacy log leaked")
	}
	for _, key := range []string{`"service":"payment_service"`, `"request_id":""`, `"trace_id":""`, `"session_id":""`} {
		if !strings.Contains(text, key) {
			t.Fatalf("missing %s", key)
		}
	}
}
