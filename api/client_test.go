package api

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	beego "github.com/beego/beego/v2/server/web"
	trace "github.com/msys/go-common/trace"
)

func TestInternalForwardingAndRedirect(t *testing.T) {
	var internal, external http.Header
	ext := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { external = r.Header.Clone() }))
	defer ext.Close()
	in := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		internal = r.Header.Clone()
		http.Redirect(w, r, ext.URL, http.StatusFound)
	}))
	defer in.Close()
	keys := []string{"customerBaseUrl", "systemBaseUrl", "hubtelReceiveBaseUrl", "hubtelSendBaseUrl", "hubtelNameInquiryBaseUrl"}
	for _, key := range keys {
		v, _ := beego.AppConfig.String(key)
		defer beego.AppConfig.Set(key, v)
		_ = beego.AppConfig.Set(key, "")
	}
	_ = beego.AppConfig.Set("customerBaseUrl", in.URL)
	ctx := trace.WithIDs(context.Background(), trace.IDs{RequestID: "request_123", TraceID: "trace_123", SessionID: "session_123"})
	c := Client{Request: NewRequest(in.URL, "/", GET), Type_: "params"}
	response, err := c.SendRequest(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	if internal.Get(trace.HeaderRequestID) != "request_123" || internal.Get(trace.HeaderSessionID) != "session_123" {
		t.Fatal(internal)
	}
	if external.Get(trace.HeaderRequestID) != "" || external.Get(trace.HeaderTraceID) != "" || external.Get(trace.HeaderSessionID) != "" {
		t.Fatal("redirect leaked IDs")
	}
	_ = beego.AppConfig.Set("hubtelReceiveBaseUrl", in.URL)
	if isInternalHost(in.URL) {
		t.Fatal("Hubtel must override internal allowlist")
	}
}

func TestThirdPartyStripsCallerHeadersAndCancellation(t *testing.T) {
	var got http.Header
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { got = r.Header.Clone() }))
	defer server.Close()
	old, _ := beego.AppConfig.String("customerBaseUrl")
	defer beego.AppConfig.Set("customerBaseUrl", old)
	_ = beego.AppConfig.Set("customerBaseUrl", "")
	req := NewRequest(server.URL, "/", GET)
	req.HeaderField["x-request-id"] = "request_123"
	c := Client{Request: req, Type_: "params"}
	ctx := trace.WithIDs(context.Background(), trace.IDs{RequestID: "request_123"})
	res, err := c.SendRequest(ctx)
	if err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	if got.Get(trace.HeaderRequestID) != "" {
		t.Fatal("third-party trace header leaked")
	}
	cancelled, cancel := context.WithCancel(ctx)
	cancel()
	if res, err = c.SendRequest(cancelled); err == nil {
		res.Body.Close()
		t.Fatal("expected cancellation")
	}
}
