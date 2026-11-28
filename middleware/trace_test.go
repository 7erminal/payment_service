package middleware

import (
	"bytes"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	trace "github.com/msys/go-common/trace"
)

func TestTraceAndAccess(t *testing.T) {
	var logs bytes.Buffer
	old := slog.Default()
	defer slog.SetDefault(old)
	trace.ConfigureCapture(&logs)
	h := Middleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ids := trace.FromContext(r.Context())
		if ids.RequestID != "request_123" || ids.TraceID != "request_123" || ids.SessionID != "session_123" {
			t.Errorf("unexpected ids: %#v", ids)
		}
		trace.FromState(r.Context()).MatchedRoute = "/v1/payments/:id"
		w.WriteHeader(http.StatusAccepted)
		_, _ = w.Write([]byte("ok"))
	}), Config{AccessLogger: slog.New(slog.NewJSONHandler(&logs, nil))})
	r := httptest.NewRequest("POST", "/v1/payments/private?secret=value", nil)
	r.Header.Set("X-Request-Id", "request_123")
	r.Header.Set("X-Session-Id", "session_123")
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	if w.Code != http.StatusAccepted || w.Header().Get("X-Request-Id") != "request_123" || w.Header().Get("X-Trace-Id") != "request_123" {
		t.Fatal(w)
	}
	var row map[string]interface{}
	if err := json.Unmarshal(bytes.TrimSpace(logs.Bytes()), &row); err != nil {
		t.Fatal(err)
	}
	if row["msg"] != "access" || row["status"] != float64(202) || row["bytes"] != float64(2) {
		t.Fatal(row)
	}
	if strings.Contains(logs.String(), "secret") || strings.Contains(logs.String(), "private") {
		t.Fatal("sensitive request data logged")
	}
}

func TestInvalidIDsAndPanic(t *testing.T) {
	var logs bytes.Buffer
	old := slog.Default()
	defer slog.SetDefault(old)
	trace.ConfigureCapture(&logs)
	h := Middleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { panic("sensitive panic") }), Config{AccessLogger: slog.New(slog.NewJSONHandler(&logs, nil))})
	r := httptest.NewRequest("GET", "/", nil)
	r.Header.Set("X-Request-Id", "invalid!")
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	id := w.Header().Get("X-Request-Id")
	if w.Code != 500 || !trace.IsValidID(id) || w.Header().Get("X-Trace-Id") != id {
		t.Fatal(w.Code, id)
	}
	var body trace.ErrorBody
	if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil || body.Error.Code != "internal_error" || body.Error.RequestID != id {
		t.Fatal(body, err)
	}
	if strings.Contains(logs.String(), "invalid!") || strings.Contains(logs.String(), "sensitive panic") || strings.Contains(w.Body.String(), "stack") {
		t.Fatal("sensitive value leaked")
	}
	if strings.Count(logs.String(), `"msg":"access"`) != 1 {
		t.Fatal(logs.String())
	}
}
