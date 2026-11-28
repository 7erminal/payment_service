package api

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/astaxie/beego/httplib"
	beego "github.com/beego/beego/v2/server/web"
	gctrace "github.com/msys/go-common/trace"
)

type Client struct {
	Request *Request
	Type_   string
}

// SendRequest propagates context and forwards IDs only to configured internal
// origins, never to Hubtel. The underlying v1 httplib exposes its request; attach
// the context before its DoRequest prepares the URL and executes it.
func (c *Client) SendRequest(ctx context.Context) (*http.Response, error) {
	fullURL := c.Request.BaseURL + c.Request.Path
	req := httplib.NewBeegoRequest(fullURL, c.Request.Method.String())
	for key, value := range c.Request.HeaderField {
		// Do not allow caller-provided tracing headers to bypass the policy.
		if isTraceHeader(key) {
			continue
		}
		req.Header(key, value)
	}
	if isInternalHost(fullURL) {
		h := make(http.Header)
		gctrace.ApplyToHeader(h, gctrace.FromContext(ctx))
		for k, v := range h {
			if len(v) != 0 {
				req.Header(k, v[0])
			}
		}
	}
	for key, value := range c.Request.FileField {
		req.PostFile(key, value)
	}
	if c.Type_ == "params" {
		for key, value := range c.Request.Params {
			req.Param(key, value)
		}
	} else if c.Type_ == "body" {
		var err error
		if c.Request.InterfaceParams == nil {
			_, err = req.JSONBody(c.Request.Params)
		} else {
			_, err = req.JSONBody(c.Request.InterfaceParams)
		}
		if err != nil {
			return nil, err
		}
	}
	// Redirects may cross trust boundaries. Remove IDs whenever the destination
	// is not allowlisted, including Hubtel even if misconfigured as internal.
	req.SetCheckRedirect(func(r *http.Request, via []*http.Request) error {
		if len(via) >= 10 {
			return errors.New("too many redirects")
		}
		if !isInternalHost(r.URL.String()) {
			r.Header.Del(gctrace.HeaderRequestID)
			r.Header.Del(gctrace.HeaderTraceID)
			r.Header.Del(gctrace.HeaderSessionID)
		}
		return nil
	})
	r := req.GetRequest()
	*r = *r.WithContext(ctx)
	start := time.Now()
	res, err := req.Response()
	if st := gctrace.FromState(ctx); st != nil {
		st.UpstreamService = "outbound"
		st.UpstreamDuration = time.Since(start)
		if err != nil {
			st.Outcome, st.ErrorType = gctrace.ClassifyError(err)
		} else if res != nil {
			st.UpstreamStatus = res.StatusCode
			if res.StatusCode >= 500 {
				st.Outcome = gctrace.OutcomeUpstream5xx
				st.ErrorType = "http_5xx"
			}
		}
	}
	return res, err
}

func isTraceHeader(k string) bool {
	return strings.EqualFold(k, gctrace.HeaderRequestID) || strings.EqualFold(k, gctrace.HeaderTraceID) || strings.EqualFold(k, gctrace.HeaderSessionID)
}

func sameOrigin(a, b *url.URL) bool {
	return a != nil && b != nil && a.User == nil && b.User == nil && a.Host != "" &&
		(a.Scheme == "http" || a.Scheme == "https") && strings.EqualFold(a.Scheme, b.Scheme) && strings.EqualFold(a.Host, b.Host)
}

func isInternalHost(raw string) bool {
	target, err := url.Parse(raw)
	if err != nil || target.Host == "" {
		return false
	}
	// Hubtel destinations always override the internal allowlist.
	for _, key := range []string{"hubtelReceiveBaseUrl", "hubtelSendBaseUrl", "hubtelNameInquiryBaseUrl"} {
		value, _ := beego.AppConfig.String(key)
		u, _ := url.Parse(value)
		if sameOrigin(target, u) {
			return false
		}
	}
	for _, key := range []string{"customerBaseUrl", "systemBaseUrl"} {
		value, _ := beego.AppConfig.String(key)
		u, _ := url.Parse(value)
		if sameOrigin(target, u) {
			return true
		}
	}
	return false
}
