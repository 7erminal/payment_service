package middleware

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"

	"payment_service/controllers/functions"
	"payment_service/logging"
	"payment_service/structs/requests"
	"payment_service/trace"

	"github.com/beego/beego/v2/core/logs"
	beego "github.com/beego/beego/v2/server/web"
	"github.com/beego/beego/v2/server/web/filter/cors"
)

// ---------------------------------------------------------------------------
// Test harness: a minimal beego app with the same filters main.go uses,
// served through middleware.Trace (the way beego.RunWithMiddleWares wraps it).
// ---------------------------------------------------------------------------

type syncLogBuffer struct {
	mu  sync.Mutex
	buf strings.Builder
}

var logBuf syncLogBuffer

func resetLogs(t *testing.T) *capturedLogs {
	logBuf.mu.Lock()
	logBuf.buf.Reset()
	logBuf.mu.Unlock()
	logging.InitWithWriter(&logBuf)
	logging.SetLevel("info")
	return &capturedLogs{t: t}
}

// captured returns the current log buffer WITHOUT resetting it.
func captured(t *testing.T) *capturedLogs {
	return &capturedLogs{t: t}
}

type capturedLogs struct {
	t *testing.T
}

func (c *capturedLogs) String() string {
	logBuf.mu.Lock()
	defer logBuf.mu.Unlock()
	return logBuf.buf.String()
}

// mustNotContain fails when any of the values appear in the log output.
func (c *capturedLogs) mustNotContain(values ...string) {
	out := c.String()
	for _, v := range values {
		if v != "" && strings.Contains(out, v) {
			c.t.Fatalf("log output must not contain %q:\n%s", v, out)
		}
	}
}

func accessRecords(t *testing.T, out string) []map[string]any {
	var recs []map[string]any
	for _, l := range strings.Split(strings.TrimSpace(out), "\n") {
		if l == "" {
			continue
		}
		var rec map[string]any
		if err := json.Unmarshal([]byte(l), &rec); err != nil {
			t.Fatalf("log line is not valid JSON: %v\n%s", err, l)
		}
		if rec["msg"] == "http_request" {
			recs = append(recs, rec)
		}
	}
	return recs
}

type traceTestController struct {
	beego.Controller
}

func (c *traceTestController) Echo() {
	c.Data["json"] = map[string]string{"ok": "true"}
	c.ServeJSON()
}

func (c *traceTestController) Business() {
	ctx := c.Ctx.Request.Context()
	SetBusinessCode(ctx, "TEST_OP")
	SetOutcome(ctx, "test_outcome")
	c.Data["json"] = map[string]string{"ok": "true"}
	c.ServeJSON()
}

func (c *traceTestController) Panic() {
	panic("boom-test-panic")
}

func (c *traceTestController) PanicAfterWrite() {
	c.Ctx.ResponseWriter.Write([]byte("partial-body"))
	panic("late-boom-test-panic")
}

func (c *traceTestController) StopRunTest() {
	c.StopRun()
}

func (c *traceTestController) Abort401() {
	c.Abort("401")
}

func (c *traceTestController) RespondErrorTest() {
	RespondError(&c.Controller, 400, "validation_failed", "bad input")
}

func (c *traceTestController) Outbound() {
	// Calls the Hubtel receive-money flow against the test upstream
	// (hubtelReceiveBaseUrl is reconfigured by the calling test).
	dto := requests.HubtelMomoPaymentRequestDTO{
		CustomerName:    "Test Customer",
		CustomerMsisdn:  "+233201234567",
		CustomerEmail:   "test.customer@example.com",
		Channel:         "MTN",
		Amount:          10.5,
		ClientReference: "ref-test-0001",
		Network:         "MTN",
		ClientId:        "12345678",
		AuthKey:         "TEST-AUTH-KEY-1234567890",
	}
	functions.HubtelRequestViaMobileMoney(c.Ctx.Request.Context(), &c.Controller, dto)
}

func init() {
	_, file, _, _ := runtime.Caller(0)
	apppath, _ := filepath.Abs(filepath.Join(filepath.Dir(file), ".."+string(filepath.Separator)))
	beego.TestBeegoInit(apppath)

	// Mirror main.go: beego's recover is disabled; our middleware owns it.
	beego.BConfig.RecoverFunc = nil
	// Keep beego's dev access line out of test output.
	logs.SetLevel(logs.LevelInformational)

	beego.Router("/trace-test/echo", &traceTestController{}, "get:Echo;post:Echo")
	beego.Router("/trace-test/business", &traceTestController{}, "get:Business")
	beego.Router("/trace-test/panic", &traceTestController{}, "get:Panic")
	beego.Router("/trace-test/panic-after-write", &traceTestController{}, "get:PanicAfterWrite")
	beego.Router("/trace-test/stop-run", &traceTestController{}, "get:StopRunTest")
	beego.Router("/trace-test/abort-401", &traceTestController{}, "get:Abort401")
	beego.Router("/trace-test/respond-error", &traceTestController{}, "get:RespondErrorTest")
	beego.Router("/trace-test/outbound", &traceTestController{}, "get:Outbound")

	// Same CORS configuration as main.go so preflight responses can be
	// compared through and around the wrapper.
	beego.InsertFilter("*", beego.BeforeRouter, cors.Allow(&cors.Options{
		AllowOrigins:     []string{"http://localhost:3000", "http://localhost:8000"},
		AllowMethods:     []string{"PUT", "PATCH", "POST", "GET", "DELETE"},
		AllowHeaders:     []string{"Origin", "Content-Type", "X-Requested-With"},
		ExposeHeaders:    []string{"Content-Length"},
		AllowCredentials: true,
	}))
	beego.InsertFilter("*", beego.BeforeExec, RoutePattern())
}

func wrapped() http.Handler {
	return Trace(beego.BeeApp.Handlers)
}

func serve(t *testing.T, method, path string, headers map[string]string) *httptest.ResponseRecorder {
	t.Helper()
	r := httptest.NewRequest(method, path, nil)
	for k, v := range headers {
		r.Header.Set(k, v)
	}
	w := httptest.NewRecorder()
	wrapped().ServeHTTP(w, r)
	return w
}

func serveUnwrapped(t *testing.T, method, path string, headers map[string]string) *httptest.ResponseRecorder {
	t.Helper()
	// beego's defaultRecoverPanic swallows ErrAbort (StopRun/Abort) without
	// touching the response; replicate that so the unwrapped baseline matches
	// production semantics (RecoverFunc is nil in this harness).
	defer func() {
		if r := recover(); r != nil && r != beego.ErrAbort {
			panic(r)
		}
	}()
	r := httptest.NewRequest(method, path, nil)
	for k, v := range headers {
		r.Header.Set(k, v)
	}
	w := httptest.NewRecorder()
	beego.BeeApp.Handlers.ServeHTTP(w, r)
	return w
}

// assertUnchanged verifies the wrapper did not change status, body or
// existing headers of an existing path (headers added by the wrapper are the
// trace response headers only).
func assertUnchanged(t *testing.T, method, path string, headers map[string]string) {
	t.Helper()
	before := serveUnwrapped(t, method, path, headers)
	after := serve(t, method, path, headers)

	if before.Code != after.Code {
		t.Fatalf("%s %s: status changed %d -> %d", method, path, before.Code, after.Code)
	}
	if before.Body.String() != after.Body.String() {
		t.Fatalf("%s %s: body changed\nbefore: %q\nafter:  %q", method, path, before.Body.String(), after.Body.String())
	}
	for k, vs := range before.Header() {
		kl := strings.ToLower(k)
		if kl == "date" || kl == "content-length" {
			continue
		}
		for i, v := range vs {
			if after.Header().Get(k) != v && i == 0 {
				t.Fatalf("%s %s: header %s changed: %q -> %q", method, path, k, v, after.Header().Get(k))
			}
		}
	}
}

// ---------------------------------------------------------------------------
// Header handling
// ---------------------------------------------------------------------------

func TestValidHeadersAreStoredAndEchoed(t *testing.T) {
	resetLogs(t)
	w := serve(t, "GET", "/trace-test/echo", map[string]string{
		"X-Session-Id": "sess_1a2b3c4d",
		"X-Trace-Id":   "trace_9f86d081",
		"X-Request-Id": "req_2c26b46b",
	})
	if w.Code != 200 {
		t.Fatalf("status = %d, want 200", w.Code)
	}
	if got := w.Header().Get(trace.HeaderRequestID); got != "req_2c26b46b" {
		t.Fatalf("X-Request-Id = %q, want the inbound value", got)
	}
	if got := w.Header().Get(trace.HeaderTraceID); got != "trace_9f86d081" {
		t.Fatalf("X-Trace-Id = %q, want the inbound value", got)
	}

	recs := accessRecords(t, resetLogsOut())
	if len(recs) != 1 {
		t.Fatalf("want exactly one access line, got %d:\n%s", len(recs), resetLogsOut())
	}
	for _, k := range []string{"session_id", "trace_id", "request_id", "service"} {
		if recs[0][k] == nil {
			t.Fatalf("access line missing %s: %v", k, recs[0])
		}
	}
	if recs[0]["session_id"] != "sess_1a2b3c4d" || recs[0]["trace_id"] != "trace_9f86d081" || recs[0]["request_id"] != "req_2c26b46b" {
		t.Fatalf("access line IDs wrong: %v", recs[0])
	}
}

func resetLogsOut() string {
	logBuf.mu.Lock()
	defer logBuf.mu.Unlock()
	return logBuf.buf.String()
}

func TestMissingHeadersAreGenerated(t *testing.T) {
	resetLogs(t)
	w := serve(t, "GET", "/trace-test/echo", nil)
	if w.Code != 200 {
		t.Fatalf("headerless direct call must keep working, got %d", w.Code)
	}
	reqID := w.Header().Get(trace.HeaderRequestID)
	traceID := w.Header().Get(trace.HeaderTraceID)
	if !trace.IsValidID(reqID) {
		t.Fatalf("generated request id invalid: %q", reqID)
	}
	if traceID != reqID {
		t.Fatalf("missing trace id must fall back to request id: %q vs %q", traceID, reqID)
	}
	recs := accessRecords(t, resetLogsOut())
	if len(recs) != 1 {
		t.Fatalf("want one access line, got %d", len(recs))
	}
	if recs[0]["session_id"] != "" {
		t.Fatalf("session_id should be empty when not supplied: %v", recs[0])
	}
}

func TestInvalidAndInjectionHeadersAreDiscarded(t *testing.T) {
	bad := []string{
		"short",                                   // too short (7)
		strings.Repeat("a", 65),                   // too long
		"has space",                               // space
		"<script>alert(1)</script>",               // html injection
		"a\nX-Injected: yes",                      // header injection
		"a\r\nb",                                  // CRLF
		"../../etc/passwd",                        // traversal
		"abcé12345",                               // unicode
		"{{7*7}}",                                 // template injection
		"' OR 1=1 --",                             // sql-ish injection
	}
	for _, v := range bad {
		resetLogs(t)
		w := serve(t, "GET", "/trace-test/echo", map[string]string{
			"X-Request-Id": v,
			"X-Trace-Id":   v,
			"X-Session-Id": v,
		})
		if w.Code != 200 {
			t.Fatalf("invalid header must not break the request (%q): %d", v, w.Code)
		}
		reqID := w.Header().Get(trace.HeaderRequestID)
		if !trace.IsValidID(reqID) || reqID == v {
			t.Fatalf("invalid request id must be replaced by a generated one, got %q (input %q)", reqID, v)
		}
		if w.Header().Get(trace.HeaderTraceID) != reqID {
			t.Fatalf("invalid trace id must fall back to the (generated) request id")
		}
		// The raw invalid value must never reach the logs.
		captured(t).mustNotContain(v)
	}
}

// ---------------------------------------------------------------------------
// Panic recovery
// ---------------------------------------------------------------------------

func panicBodyChecks(t *testing.T, w *httptest.ResponseRecorder) string {
	t.Helper()
	if w.Code != 500 {
		t.Fatalf("status = %d, want 500", w.Code)
	}
	body := w.Body.String()
	if strings.Contains(body, "goroutine") || strings.Contains(body, "panic") || strings.Contains(body, ".go:") {
		t.Fatalf("stack or panic details leaked to client: %s", body)
	}
	var env struct {
		Error struct {
			Code      string `json:"code"`
			Message   string `json:"message"`
			RequestID string `json:"request_id"`
		} `json:"error"`
	}
	if err := json.Unmarshal([]byte(body), &env); err != nil {
		t.Fatalf("body is not the standard envelope: %v\n%s", err, body)
	}
	if env.Error.Code != "internal_error" || env.Error.Message != "internal server error" || env.Error.RequestID == "" {
		t.Fatalf("envelope wrong: %s", body)
	}
	if env.Error.RequestID != w.Header().Get(trace.HeaderRequestID) {
		t.Fatalf("envelope request_id must match the X-Request-Id response header")
	}
	return env.Error.RequestID
}

func TestPanicInDevReturnsJSONWithoutStack(t *testing.T) {
	resetLogs(t)
	w := serve(t, "GET", "/trace-test/panic", nil)
	reqID := panicBodyChecks(t, w)
	if w.Header().Get(trace.HeaderRequestID) != reqID {
		t.Fatalf("panic response must carry the request id header")
	}
	if !strings.Contains(w.Header().Get("Content-Type"), "application/json") {
		t.Fatalf("panic response content-type = %q", w.Header().Get("Content-Type"))
	}
	// Server side: the panic is logged with the stack and the IDs.
	out := resetLogsOut()
	if !strings.Contains(out, "panic recovered") || !strings.Contains(out, "boom-test-panic") {
		t.Fatalf("panic must be logged: %s", out)
	}
	if !strings.Contains(out, "stack") {
		t.Fatalf("panic log must include the stack: %s", out)
	}
	recs := accessRecords(t, out)
	if len(recs) != 1 || recs[0]["panic"] != true || recs[0]["status"] != float64(500) {
		t.Fatalf("access line for panic wrong: %v", recs)
	}
}

func TestPanicInProdReturnsJSONWithoutErrorPage(t *testing.T) {
	defer func() { beego.BConfig.RunMode = "dev" }()
	beego.BConfig.RunMode = "prod"
	resetLogs(t)
	w := serve(t, "GET", "/trace-test/panic", nil)
	panicBodyChecks(t, w)
}

func TestPanicAfterResponseStartedIsLoggedNotReplaced(t *testing.T) {
	resetLogs(t)
	w := serve(t, "GET", "/trace-test/panic-after-write", nil)
	// The response was already committed as 200 with the partial body; the
	// middleware must not replace it.
	if w.Code != 200 {
		t.Fatalf("committed response status must not change, got %d", w.Code)
	}
	if !strings.Contains(w.Body.String(), "partial-body") {
		t.Fatalf("committed body must be preserved: %q", w.Body.String())
	}
	if strings.Contains(w.Body.String(), "internal_error") {
		t.Fatalf("committed response must not be replaced by the error envelope: %q", w.Body.String())
	}
	out := resetLogsOut()
	if !strings.Contains(out, "panic recovered after response started") {
		t.Fatalf("post-response panic must be logged: %s", out)
	}
	recs := accessRecords(t, out)
	if len(recs) != 1 || recs[0]["panic"] != true || recs[0]["status"] != float64(200) {
		t.Fatalf("access line for post-response panic wrong: %v", recs)
	}
}

func TestStopRunIsUnchanged(t *testing.T) {
	resetLogs(t)
	w := serve(t, "GET", "/trace-test/stop-run", nil)
	if w.Code == 500 {
		t.Fatalf("StopRun must not produce a 500")
	}
	if strings.Contains(w.Body.String(), "internal_error") {
		t.Fatalf("StopRun must not produce an error envelope: %q", w.Body.String())
	}
	out := resetLogsOut()
	if strings.Contains(out, "panic recovered") {
		t.Fatalf("StopRun/ErrAbort must not be logged as a panic: %s", out)
	}
	if len(accessRecords(t, out)) != 1 {
		t.Fatalf("StopRun must still produce its access line: %s", out)
	}
}

// ---------------------------------------------------------------------------
// Existing paths are unchanged through the wrapper
// ---------------------------------------------------------------------------

func TestEarlyNotFoundResponseGetsHeadersAndUnmatchedRoute(t *testing.T) {
	resetLogs(t)
	w := serve(t, "GET", "/trace-test/does-not-exist", nil)
	if w.Code != 404 {
		t.Fatalf("status = %d, want 404", w.Code)
	}
	if !trace.IsValidID(w.Header().Get(trace.HeaderRequestID)) {
		t.Fatalf("early 404 response must still carry X-Request-Id")
	}
	if w.Header().Get(trace.HeaderTraceID) == "" {
		t.Fatalf("early 404 response must still carry X-Trace-Id")
	}
	recs := accessRecords(t, resetLogsOut())
	if len(recs) != 1 {
		t.Fatalf("want one access line for the early response, got %d", len(recs))
	}
	if recs[0]["route"] != "unmatched" {
		t.Fatalf("unmatched route must log route=unmatched: %v", recs[0])
	}
	if recs[0]["status"] != float64(404) {
		t.Fatalf("access line status wrong: %v", recs[0])
	}
}

func TestWrapperDoesNotChangeExistingPaths(t *testing.T) {
	// 404 (early exit)
	assertUnchanged(t, "GET", "/trace-test/does-not-exist", nil)
	// CORS preflight (OPTIONS)
	assertUnchanged(t, "OPTIONS", "/trace-test/echo", map[string]string{
		"Origin":                        "http://localhost:3000",
		"Access-Control-Request-Method": "POST",
	})
	// Static file
	assertUnchanged(t, "GET", "/static/js/reload.min.js", nil)
	// Normal JSON endpoint
	assertUnchanged(t, "GET", "/trace-test/echo", nil)
	// Abort path
	assertUnchanged(t, "GET", "/trace-test/abort-401", nil)
}

// ---------------------------------------------------------------------------
// Error helper and access-log fields
// ---------------------------------------------------------------------------

func TestRespondErrorIncludesRequestID(t *testing.T) {
	resetLogs(t)
	w := serve(t, "GET", "/trace-test/respond-error", map[string]string{
		"X-Request-Id": "req_2c26b46b",
	})
	if w.Code != 400 {
		t.Fatalf("status = %d, want 400", w.Code)
	}
	var env struct {
		Error struct {
			Code      string `json:"code"`
			Message   string `json:"message"`
			RequestID string `json:"request_id"`
		} `json:"error"`
	}
	if err := json.Unmarshal([]byte(w.Body.String()), &env); err != nil {
		t.Fatalf("body not JSON: %v\n%s", err, w.Body.String())
	}
	if env.Error.Code != "validation_failed" || env.Error.Message != "bad input" {
		t.Fatalf("envelope wrong: %s", w.Body.String())
	}
	if env.Error.RequestID != "req_2c26b46b" {
		t.Fatalf("request_id = %q, want the request's id", env.Error.RequestID)
	}
}

func TestAccessLogRouteAndNoQueryValues(t *testing.T) {
	resetLogs(t)
	w := serve(t, "GET", "/trace-test/echo?password=hunter2&session=secret-session-value", nil)
	if w.Code != 200 {
		t.Fatalf("status = %d", w.Code)
	}
	recs := accessRecords(t, resetLogsOut())
	if len(recs) != 1 {
		t.Fatalf("want exactly one access line, got %d:\n%s", len(recs), resetLogsOut())
	}
	rec := recs[0]
	if rec["path"] != "/trace-test/echo" {
		t.Fatalf("path must exclude the query string: %v", rec["path"])
	}
	if rec["route"] != "/trace-test/echo" {
		t.Fatalf("route should be the matched pattern: %v", rec["route"])
	}
	if rec["method"] != "GET" || rec["status"] != float64(200) {
		t.Fatalf("method/status wrong: %v", rec)
	}
	if _, ok := rec["duration_ms"]; !ok {
		t.Fatalf("duration_ms missing: %v", rec)
	}
	if _, ok := rec["bytes"]; !ok {
		t.Fatalf("bytes missing: %v", rec)
	}
	captured(t).mustNotContain("hunter2", "secret-session-value")
}

func TestAccessLogBusinessCodeAndOutcome(t *testing.T) {
	resetLogs(t)
	serve(t, "GET", "/trace-test/business", nil)
	recs := accessRecords(t, resetLogsOut())
	if len(recs) != 1 {
		t.Fatalf("want one access line, got %d", len(recs))
	}
	if recs[0]["business_code"] != "TEST_OP" || recs[0]["outcome"] != "test_outcome" {
		t.Fatalf("business_code/outcome missing: %v", recs[0])
	}
}

func TestAccessLogEmittedAtErrorLogLevel(t *testing.T) {
	resetLogs(t)
	logging.SetLevel("error")
	defer logging.SetLevel("info")
	w := serve(t, "GET", "/trace-test/echo", nil)
	if w.Code != 200 {
		t.Fatalf("status = %d", w.Code)
	}
	if len(accessRecords(t, resetLogsOut())) != 1 {
		t.Fatalf("access line must be emitted even with LOG_LEVEL=error: %s", resetLogsOut())
	}
}

// ---------------------------------------------------------------------------
// Outbound call through the full stack: no sensitive data in logs, IDs never
// forwarded to non-allowlisted hosts.
// ---------------------------------------------------------------------------

func TestOutboundCallNoSensitiveDataInLogs(t *testing.T) {
	var gotAuth, gotReqID string
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotAuth = r.Header.Get("Authorization")
		gotReqID = r.Header.Get(trace.HeaderRequestID)
		w.Write([]byte(`{}`))
	}))
	defer upstream.Close()
	beego.AppConfig.Set("hubtelReceiveBaseUrl", upstream.URL)

	resetLogs(t)
	// INTERNAL_TRACE_HOSTS is intentionally unset: nothing is forwarded.
	t.Setenv("INTERNAL_TRACE_HOSTS", "")
	w := serve(t, "GET", "/trace-test/outbound", map[string]string{
		"X-Session-Id": "sess_1a2b3c4d",
		"X-Trace-Id":   "trace_9f86d081",
		"X-Request-Id": "req_2c26b46b",
	})
	if w.Code != 200 {
		t.Fatalf("status = %d, body: %s", w.Code, w.Body.String())
	}

	// The third party still receives the Authorization header (unchanged
	// behaviour) but never the trace IDs.
	if gotAuth != "Basic TEST-AUTH-KEY-1234567890" {
		t.Fatalf("Authorization must be sent unchanged, got %q", gotAuth)
	}
	if gotReqID != "" {
		t.Fatalf("trace IDs must not be forwarded to non-allowlisted hosts, got X-Request-Id=%q", gotReqID)
	}

	// The logs must not contain the auth key, the msisdn, the email or the
	// Authorization header at all.
	captured(t).mustNotContain(
		"TEST-AUTH-KEY-1234567890",
		"+233201234567",
		"test.customer@example.com",
		"Authorization",
	)
	// The business reference may appear (it is a business field), the IDs
	// must be on every migrated line.
	out := resetLogsOut()
	if !strings.Contains(out, `"request_id":"req_2c26b46b"`) {
		t.Fatalf("migrated log lines must carry request_id: %s", out)
	}
}
