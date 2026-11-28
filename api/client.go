package api

import (
	"context"
	"net"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"

	"payment_service/logging"
	"payment_service/trace"

	"github.com/astaxie/beego/httplib"
)

type Client struct {
	Request *Request
	Type_   string
}

// SendRequest performs the request without a tracing context (e.g. from
// code outside the request path). It is kept for backwards compatibility.
func (c *Client) SendRequest() (*http.Response, error) {
	return c.SendRequestWithContext(context.Background())
}

// SendRequestWithContext performs the request using ctx.
//
// The three trace identifiers carried by ctx (X-Session-Id, X-Trace-Id,
// X-Request-Id) are forwarded UNCHANGED — the SAME request id is never
// re-minted here — but only to hosts on the INTERNAL_TRACE_HOSTS
// allowlist. Third parties (Hubtel etc.) never receive the IDs.
//
// The client (astaxie beego/httplib) has no context support, so:
//   - a ctx deadline is translated into connect/read-write timeouts
//     (defaults stay 60s/60s, unchanged);
//   - cancellation is not propagated mid-flight.
//
// No request/response bodies, Authorization headers or query strings are
// logged here.
func (c *Client) SendRequestWithContext(ctx context.Context) (*http.Response, error) {
	// TODO: BaseURLとPathのvalidation
	fullURL := c.Request.BaseURL + c.Request.Path
	logOutbound(ctx, fullURL, c.Request.Method.String())

	beegoRequest := httplib.NewBeegoRequest(
		fullURL,
		c.Request.Method.String())
	for key, value := range c.Request.HeaderField {
		beegoRequest.Header(key, value)
	}
	forwardTraceHeaders(ctx, fullURL, beegoRequest)
	applyDeadline(ctx, beegoRequest)
	for key, value := range c.Request.FileField {
		if _, err := os.Stat(value); err != nil {
			// Keep legacy behaviour (field dropped on error) without
			// logging the file name or its contents.
			logging.For(ctx).Warn("Outbound file field unavailable", "field", key)
			value = ""
		}
		beegoRequest.PostFile(key, value)
	}
	if c.Type_ == "params" {
		for key, value := range c.Request.Params {
			beegoRequest.Param(key, value)
		}
	} else if c.Type_ == "body" {
		if c.Request.InterfaceParams == nil {
			beegoRequest.JSONBody(c.Request.Params)
		} else {
			beegoRequest.JSONBody(c.Request.InterfaceParams)
		}
	}

	res, err := beegoRequest.Response()
	if err != nil {
		return nil, err
	}
	return res, nil
}

// logOutbound records the outbound call with host only — never the full
// URL (some third-party paths carry the msisdn in the query string) and
// never headers or bodies.
func logOutbound(ctx context.Context, fullURL, method string) {
	if u, err := url.Parse(fullURL); err == nil {
		logging.For(ctx).Info("Outbound request",
			"method", method,
			"host", u.Host,
		)
	}
}

// forwardTraceHeaders forwards the SAME trace identifiers to allowlisted
// internal hosts only. An empty allowlist means nothing is forwarded.
func forwardTraceHeaders(ctx context.Context, fullURL string, req *httplib.BeegoHTTPRequest) {
	ids := trace.FromContext(ctx)
	if ids.RequestID == "" && ids.TraceID == "" && ids.SessionID == "" {
		return
	}
	u, err := url.Parse(fullURL)
	if err != nil {
		return
	}
	if !internalTraceHostAllowed(u) {
		return
	}
	if ids.RequestID != "" {
		req.Header(trace.HeaderRequestID, ids.RequestID)
	}
	if ids.TraceID != "" {
		req.Header(trace.HeaderTraceID, ids.TraceID)
	}
	if ids.SessionID != "" {
		req.Header(trace.HeaderSessionID, ids.SessionID)
	}
}

// applyDeadline translates the ctx deadline into the client's connect and
// read-write timeouts so bounded-timeout contexts are honoured. When no
// deadline is set the astaxie defaults (60s/60s) apply, unchanged.
func applyDeadline(ctx context.Context, req *httplib.BeegoHTTPRequest) {
	if dl, ok := ctx.Deadline(); ok {
		remaining := time.Until(dl)
		if remaining <= 0 {
			remaining = time.Millisecond
		}
		req.SetTimeout(remaining, remaining)
	}
}

// internalTraceHostAllowed reports whether the URL's host is on the
// INTERNAL_TRACE_HOSTS allowlist (comma-separated host or host:port
// entries). Matching is case-insensitive on the hostname; an entry with a
// port requires the port to match, a bare host matches any port. Third
// parties must never be added to this list.
func internalTraceHostAllowed(u *url.URL) bool {
	raw := os.Getenv("INTERNAL_TRACE_HOSTS")
	if strings.TrimSpace(raw) == "" {
		return false
	}
	host := u.Hostname()
	port := u.Port()
	for _, entry := range strings.Split(raw, ",") {
		entry = strings.TrimSpace(entry)
		if entry == "" {
			continue
		}
		if eh, eport, err := net.SplitHostPort(entry); err == nil {
			if strings.EqualFold(eh, host) && eport == port {
				return true
			}
		} else if strings.EqualFold(entry, host) {
			return true
		}
	}
	return false
}
