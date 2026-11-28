package helpers

import (
	"context"
	"os"
	"strconv"
	"time"
)

// Bounded timeouts for request-independent work (decisions on context
// handling). Values are conservative and keep today's effective behaviour:
// the astaxie httplib client this service uses already defaults to 60s
// connect / 60s read-write timeouts.
const (
	DefaultOutboundTimeout = 60 * time.Second
	DefaultDBWriteTimeout  = 15 * time.Second
	DefaultDBReadTimeout   = 10 * time.Second
)

// OutboundCallCtx returns a context for payment initiation/confirmation
// calls (Hubtel or internal services): it is DETACHED from the request
// context — a client disconnect does not abort an in-flight payment call —
// but carries a bounded timeout. Context values (trace IDs) survive
// context.WithoutCancel, so logging and allowlist-based header forwarding
// keep working.
func OutboundCallCtx(ctx context.Context) (context.Context, context.CancelFunc) {
	return context.WithTimeout(context.WithoutCancel(ctx), outboundTimeout())
}

// WriteDBCtx returns a context for DB writes: detached from the request
// (in-flight INSERT/UPDATE are not aborted when a client disconnects) with
// a bounded timeout.
func WriteDBCtx(ctx context.Context) (context.Context, context.CancelFunc) {
	return context.WithTimeout(context.WithoutCancel(ctx), DefaultDBWriteTimeout)
}

// ReadDBCtx returns a context for DB reads: the request context plus a
// bounded timeout.
func ReadDBCtx(ctx context.Context) (context.Context, context.CancelFunc) {
	return context.WithTimeout(ctx, DefaultDBReadTimeout)
}

func outboundTimeout() time.Duration {
	if v := os.Getenv("PAYMENT_HTTP_TIMEOUT_SECONDS"); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n > 0 {
			return time.Duration(n) * time.Second
		}
	}
	return DefaultOutboundTimeout
}
