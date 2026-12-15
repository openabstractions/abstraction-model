package service

import (
	"context"
	"time"

	wire "github.com/openabstractions/abstraction-model/go/abstraction/model/api"
)

// checkTime is how long each permission check of a call may take: the
// caller's timeout_ms. A call without one has no limit of its own (0).
type checkTime time.Duration

// callCheckTime reads the caller's timeout_ms from frame. ctx gives the
// values; its own deadline and cancel are left out.
func callCheckTime(ctx context.Context, frame []byte) checkTime {
	timed, cancel := wire.CallContext(context.WithoutCancel(ctx), frame)
	defer cancel()
	if deadline, ok := timed.Deadline(); ok {
		return checkTime(max(time.Until(deadline), 0))
	}
	return 0
}

// bound is ctx ending also after the caller's time from now.
func (c checkTime) bound(ctx context.Context) (context.Context, context.CancelFunc) {
	if c == 0 {
		return ctx, func() {}
	}
	return context.WithTimeout(ctx, time.Duration(c))
}
