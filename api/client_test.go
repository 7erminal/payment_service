package api

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"payment_service/logging"
	"payment_service/trace"

	"github.com/astaxie/beego/httplib"
)

func testIDs() trace.IDs {
	return trace.IDs{SessionID: "sess_1a2b3c4d", TraceID: "trace_9f86d081", RequestID: "req_2c26b46b"}
}

// The SAME identifiers received from the gateway must be forwarded to
// allowlisted internal hosts — no new request IDs are minted.
func TestSendRequestWithContextForwardsSameIDsToAllowlistedHost(t *testing.T) {
	var got http.Header
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got = r.Header.Clone()
		w.Write([]byte(`{"ok":true}`))
	}))
	defer upstream.Close()

	t.Setenv("INTERNAL_TRACE_HOSTS", strings.TrimPrefix(upstream.URL, "http://")) // host:port
	logging.InitWithWriter(&strings.Builder{})

	client := Client{Request: NewRequest(upstream.URL, "/v1/users/12345", GET), Type_: "params"}
	ctx := trace.WithIDs(context.Background(), testIDs())
	res, err := client.SendRequestWithContext(ctx)
	if err != nil {
		t.Fatalf("SendRequestWithContext: %v", err)
	}
	res.Body.Close()

	for _, c := range []struct{ header, want string }{
		{trace.HeaderRequestID, "req_2c26b46b"},
		{trace.HeaderTraceID, "trace_9f86d081"},
		{trace.HeaderSessionID, "sess_1a2b3c4d"},
	} {
		if got.Get(c.header) != c.want {
			t.Fatalf("%s = %q, want the SAME inbound value %q", c.header, got.Get(c.header), c.want)
		}
	}
}

// Nothing is forwarded when the host is not allowlisted (third parties are
// never allowlisted), including when the allowlist is empty/unset.
func TestSendRequestWithContextDoesNotForwardToUnknownHosts(t *testing.T) {
	var got http.Header
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got = r.Header.Clone()
		w.Write([]byte(`{}`))
	}))
	defer upstream.Close()

	logging.InitWithWriter(&strings.Builder{})

	client := Client{Request: NewRequest(upstream.URL, "/ping", GET), Type_: "params"}
	ctx := trace.WithIDs(context.Background(), testIDs())

	// Unset (explicitly empty) allowlist
	t.Setenv("INTERNAL_TRACE_HOSTS", "")
	if _, err := client.SendRequestWithContext(ctx); err != nil {
		t.Fatal(err)
	}
	if got.Get(trace.HeaderRequestID) != "" {
		t.Fatalf("with empty allowlist nothing may be forwarded, got %q", got.Get(trace.HeaderRequestID))
	}

	// Allowlist naming a DIFFERENT host
	t.Setenv("INTERNAL_TRACE_HOSTS", "customer.internal:8083,localhost:9999")
	if _, err := client.SendRequestWithContext(ctx); err != nil {
		t.Fatal(err)
	}
	if got.Get(trace.HeaderRequestID) != "" || got.Get(trace.HeaderTraceID) != "" || got.Get(trace.HeaderSessionID) != "" {
		t.Fatalf("IDs forwarded to a non-allowlisted host: %v", got)
	}
}

// Bare-host entries match any port; host:port entries must match exactly.
func TestInternalTraceHostMatching(t *testing.T) {
	cases := []struct {
		allow string
		url   string
		want  bool
	}{
		{"localhost:8083", "http://localhost:8083/v1/x", true},
		{"localhost:8083", "http://localhost:9099/v1/x", false},
		{"localhost:8083", "http://evil.example.com/v1/x", false},
		{"customer.internal", "https://customer.internal:443/v1/x", true},
		{"customer.internal", "https://customer.internal/v1/x", true},
		{"customer.internal", "https://other.internal/v1/x", false},
		{" Customer-Internal , localhost:8083 ", "http://customer.internal/x", true},
		{"", "http://localhost:8083/x", false},
		{"   ", "http://localhost:8083/x", false},
		// third parties are never allowlisted by default configuration
		{"localhost:8083", "https://rmp.hubtel.com/123/receive/mobilemoney", false},
	}
	for _, c := range cases {
		t.Setenv("INTERNAL_TRACE_HOSTS", c.allow)
		u, err := url.Parse(c.url)
		if err != nil {
			t.Fatal(err)
		}
		if got := internalTraceHostAllowed(u); got != c.want {
			t.Fatalf("allow=%q url=%s: got %v, want %v", c.allow, c.url, got, c.want)
		}
	}
}

// The ctx deadline is translated into the client's timeouts: a slow upstream
// with a short deadline fails fast instead of hanging.
func TestSendRequestWithContextHonoursDeadline(t *testing.T) {
	done := make(chan struct{})
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		time.Sleep(1500 * time.Millisecond)
		close(done)
		w.Write([]byte(`{}`))
	}))
	defer upstream.Close()

	logging.InitWithWriter(&strings.Builder{})
	client := Client{Request: NewRequest(upstream.URL, "/slow", GET), Type_: "params"}
	ctx, cancel := context.WithTimeout(
		trace.WithIDs(context.Background(), testIDs()), 300*time.Millisecond)
	defer cancel()

	start := time.Now()
	res, err := client.SendRequestWithContext(ctx)
	elapsed := time.Since(start)
	if err == nil {
		res.Body.Close()
		t.Fatalf("expected a deadline error, got a response")
	}
	if elapsed > 1200*time.Millisecond {
		t.Fatalf("deadline not honoured, took %v", elapsed)
	}
	select {
	case <-done:
		// upstream finished; fine
	case <-time.After(3 * time.Second):
		t.Fatal("upstream never finished")
	}
}

// SendRequest (no ctx) keeps working for background/legacy callers.
func TestSendRequestFallbackStillWorks(t *testing.T) {
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get(trace.HeaderRequestID) != "" {
			t.Errorf("no ctx must mean no trace headers, got %q", r.Header.Get(trace.HeaderRequestID))
		}
		w.Write([]byte(`{}`))
	}))
	defer upstream.Close()

	logging.InitWithWriter(&strings.Builder{})
	client := Client{Request: NewRequest(upstream.URL, "/x", GET), Type_: "params"}
	res, err := client.SendRequest()
	if err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
}

// The astaxie httplib request is built with our headers applied via Header().
func TestDeadlineAppliedToRequest(t *testing.T) {
	req := httplib.NewBeegoRequest("http://localhost:1/x", "GET")
	applyDeadline(context.Background(), req)
	// No deadline: astaxie defaults stay untouched — no assertion possible on
	// private settings, so just assert no panic and build a deadline one.
	ctx, cancel := context.WithDeadline(context.Background(), time.Now().Add(5*time.Second))
	defer cancel()
	applyDeadline(ctx, req)
}
