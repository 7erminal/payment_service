package logging

import (
	"context"
	"encoding/json"
	"log/slog"
	"strings"
	"sync"
	"testing"

	"payment_service/trace"
)

type syncBuffer struct {
	mu  sync.Mutex
	buf strings.Builder
}

func (b *syncBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.Write(p)
}

func (b *syncBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.String()
}

func ids() trace.IDs {
	return trace.IDs{SessionID: "sess_1a2b3c4d", TraceID: "trace_9f86d081", RequestID: "req_2c26b46b"}
}

func TestForCarriesServiceAndTraceIDs(t *testing.T) {
	var buf syncBuffer
	InitWithWriter(&buf)

	For(trace.WithIDs(context.Background(), ids())).Info("hello", "k", "v")

	line := buf.String()
	for _, want := range []string{
		`"service":"payment_service"`,
		`"session_id":"sess_1a2b3c4d"`,
		`"trace_id":"trace_9f86d081"`,
		`"request_id":"req_2c26b46b"`,
		`"msg":"hello"`,
	} {
		if !strings.Contains(line, want) {
			t.Fatalf("log line missing %s: %s", want, line)
		}
	}
}

func TestForWithoutContextKeepsEmptyKeys(t *testing.T) {
	var buf syncBuffer
	InitWithWriter(&buf)

	For(context.Background()).Info("no ctx")

	line := buf.String()
	for _, want := range []string{
		`"service":"payment_service"`,
		`"session_id":""`,
		`"trace_id":""`,
		`"request_id":""`,
	} {
		if !strings.Contains(line, want) {
			t.Fatalf("log line missing %s: %s", want, line)
		}
	}
}

func TestAccessNotFilteredByLogLevel(t *testing.T) {
	var buf syncBuffer
	InitWithWriter(&buf)
	SetLevel("error")
	defer SetLevel("info")

	ctx := trace.WithIDs(context.Background(), ids())
	For(ctx).Info("app line suppressed at error level")
	Access(ctx, "http_request", slog.String("method", "GET"))

	line := buf.String()
	if strings.Contains(line, "app line suppressed at error level") {
		t.Fatalf("app line should be filtered by LOG_LEVEL=error: %s", line)
	}
	if !strings.Contains(line, `"msg":"http_request"`) {
		t.Fatalf("access line must not be filtered by LOG_LEVEL: %s", line)
	}
}

func TestAccessCarriesIDs(t *testing.T) {
	var buf syncBuffer
	InitWithWriter(&buf)

	Access(trace.WithIDs(context.Background(), ids()), "http_request")

	line := buf.String()
	for _, want := range []string{
		`"service":"payment_service"`,
		`"session_id":"sess_1a2b3c4d"`,
		`"trace_id":"trace_9f86d081"`,
		`"request_id":"req_2c26b46b"`,
		`"level":"INFO"`,
	} {
		if !strings.Contains(line, want) {
			t.Fatalf("access line missing %s: %s", want, line)
		}
	}
	// Must be a single valid JSON object.
	if err := json.Unmarshal([]byte(strings.TrimSpace(line)), &map[string]any{}); err != nil {
		t.Fatalf("access line is not valid JSON: %v\n%s", err, line)
	}
}
