package service

import (
	"context"
	"sync/atomic"
	"testing"

	download "github.com/openabstractions/abstraction-download/go"
	identity "github.com/openabstractions/abstraction-identity"
	model "github.com/openabstractions/abstraction-model/go"
	wire "github.com/openabstractions/abstraction-model/go/abstraction/model/api"
)

// The permission check of a lookup takes the caller's time, and the model's
// work runs on the call's own context.
func TestModelCheckCarriesTheCallersTime(t *testing.T) {
	deadline, ok := t.Deadline()
	if !ok {
		t.Skip("the caller's time comes from the test's deadline")
	}
	var workTimed atomic.Bool
	reg := model.NewServiceRegistry(resolverFunc{func(ctx context.Context, _ model.Ref) (download.Spec, error) {
		_, timed := ctx.Deadline()
		workTimed.Store(timed)
		return fixtureSpec(), nil
	}})
	var checkTimed atomic.Bool
	_, c := liveHostWithPolicy(t, reg, false, func(ctx context.Context, _ *identity.Peer, _ string) error {
		_, timed := ctx.Deadline()
		checkTimed.Store(timed)
		return nil
	})
	ctx, cancel := context.WithDeadline(context.Background(), deadline)
	defer cancel()
	r, err := c.WithContext(ctx).Resolve(wire.Ref{Registry: "fixture", Repo: "x"})
	if err != nil || r.Outcome != wire.LookupOutcomeResolved {
		t.Fatalf("lookup: %+v %v", r, err)
	}
	if !checkTimed.Load() {
		t.Fatal("the permission check did not carry the caller's time")
	}
	if workTimed.Load() {
		t.Fatal("the model's work ended at the permission check's time")
	}
}
