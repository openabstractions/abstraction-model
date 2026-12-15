package service

import (
	"context"
	"errors"
	"math"
	"slices"

	identity "github.com/openabstractions/abstraction-identity"
	"github.com/openabstractions/abstraction-identity/listen"
	wire "github.com/openabstractions/abstraction-model/go/abstraction/model/api"
	modelidentity "github.com/openabstractions/abstraction-model/identity"
)

// fitMargin is the local engine's per-device margin in the fit rule
// (research/first-run/DECISION.md §3).
const fitMargin = 1 << 30

// CatalogSources is what Fit reads. The runtime binds each read to its own
// services; none is asked of a registry or a weight file.
type CatalogSources struct {
	// Catalogue answers the catalogue composed from the offers of the
	// installed packages.
	Catalogue func(ctx context.Context) (Catalogue, error)
	// Pool answers the free bytes the fit rule compares against:
	// abstraction.resource/table@1's card:0 capacity minus held, or system
	// memory when the card reports no capacity.
	Pool func(ctx context.Context) (int64, error)
	// Measured reports whether Pool's figure is measured: the instrument
	// read card:0's capacity and measures every holder's use. Nil reads
	// estimated.
	Measured func(ctx context.Context) bool
	// Served lists the families runtimes already serve for one router
	// profile, from abstraction.router/router@1 Offer, paired runtimes
	// included and hosted (cloud) servers left out.
	Served  func(ctx context.Context, profile string) ([]ServedFamily, error)
	Recipes RecipeSources
}

// ServedFamily is one family a runtime serves now. Machine is empty for this
// computer and names the paired runtime otherwise.
type ServedFamily struct {
	Family  string
	Machine string
}

type catalogEntry struct {
	Title     string
	Source    wire.Ref
	Digest    string
	SizeBytes int64
	// KVBytesPerToken, StartupResidualBytes, TrainedContext and
	// ConversationSlots are the offer's own numbers; an absent one is zero
	// and adds nothing to the need.
	KVBytesPerToken      int64
	StartupResidualBytes int64
	// TrainedContext is the most tokens one conversation may hold; zero
	// leaves the use's context as the only size.
	TrainedContext int64
	// ConversationSlots is the most conversations the engine keeps resident
	// at once, each with its own context; zero reads as one.
	ConversationSlots int
	License           string
	family            string
	// base is the family of the offer this variant was made from, empty
	// when the offer names none.
	base string
}

func (e catalogEntry) need(window int64) (int64, bool) {
	if window <= 0 || e.SizeBytes <= 0 || e.KVBytesPerToken < 0 || e.StartupResidualBytes < 0 {
		return 0, false
	}
	remaining := int64(math.MaxInt64) - fitMargin
	if e.SizeBytes > remaining {
		return 0, false
	}
	remaining -= e.SizeBytes
	if e.StartupResidualBytes > remaining {
		return 0, false
	}
	remaining -= e.StartupResidualBytes
	if e.KVBytesPerToken > remaining/window {
		return 0, false
	}
	return e.SizeBytes + e.KVBytesPerToken*window + e.StartupResidualBytes + fitMargin, true
}

type catalog struct {
	Version string
	Context map[string]int64
	Uses    map[string][]string
	entries map[string]catalogEntry
}

// sortedIDs are the catalogue's entry names in byte order.
func (c catalog) sortedIDs() []string {
	ids := make([]string, 0, len(c.entries))
	for id := range c.entries {
		ids = append(ids, id)
	}
	slices.Sort(ids)
	return ids
}

// FamilyBase returns the base family the catalogue's offer for family names,
// or empty when it names none. The base need not be a family with an engine
// profile; the reader decides how to fall back.
func (k Catalogue) FamilyBase(family string) string {
	for _, id := range k.c.sortedIDs() {
		if e := k.c.entries[id]; e.family == family {
			return e.base
		}
	}
	return ""
}

// Entry returns the catalogue entry for a file outside the ranked uses, by
// its digest and size, with the smallest use context. It lets a local
// adapter use the offer's own numbers for a variant the uses do not rank.
func (k Catalogue) Entry(digest string, size int64) (wire.FitEntry, bool) {
	c := k.c
	window := int64(0)
	for _, context := range c.Context {
		if context > 0 && (window == 0 || context < window) {
			window = context
		}
	}
	for _, id := range c.sortedIDs() {
		e := c.entries[id]
		if e.Digest != digest || e.SizeBytes != size {
			continue
		}
		need, _ := e.needFor(window, e.slots())
		return wire.FitEntry{Title: e.Title, Family: e.family, Fit: wire.FitNo, Availability: wire.AvailabilityDownload,
			DownloadBytes: e.SizeBytes, NeedBytes: need, Context: window, License: e.License, Source: e.Source,
			Digest: e.Digest}, true
	}
	return wire.FitEntry{}, false
}

// poolEvidence is how sources found the pool: measured or estimated.
func poolEvidence(ctx context.Context, sources CatalogSources) *wire.PoolEvidence {
	evidence := wire.PoolEvidenceEstimated
	if sources.Measured != nil && sources.Measured(ctx) {
		evidence = wire.PoolEvidenceMeasured
	}
	return &evidence
}

// useProfile is the router profile that serves a use: code and chat are both
// answered by the chat profile.
func useProfile(use wire.CatalogUse) string {
	switch use {
	case wire.CatalogUseEmbed:
		return "embed"
	case wire.CatalogUseImage:
		return "image"
	case wire.CatalogUseVideo:
		return "video"
	}
	return "chat"
}

// FitCatalog answers catalog@1 Fit for use from the catalogue and the reads
// in sources. It reads no weight file and asks no registry (MODEL-K2). An
// entry whose family a runtime already serves is served there with nothing
// to download, this computer before a paired one; every other entry needs a
// download and fits when its files, KV cache at the use's context in each
// conversation slot, the offer's startup residual and the 1 GiB margin are
// within the free pool.
func FitCatalog(ctx context.Context, use wire.CatalogUse, sources CatalogSources) wire.FitResult {
	if !use.Known() {
		return wire.FitResult{Outcome: wire.FitOutcomeInvalid, Entries: []wire.FitEntry{}}
	}
	if sources.Catalogue == nil || sources.Pool == nil || sources.Served == nil {
		return wire.FitResult{Outcome: wire.FitOutcomeUnavailable, Entries: []wire.FitEntry{}}
	}
	k, err := sources.Catalogue(ctx)
	if err != nil {
		return wire.FitResult{Outcome: wire.FitOutcomeUnavailable, Entries: []wire.FitEntry{}}
	}
	return k.Fit(ctx, use, sources)
}

// Fit answers catalog@1 Fit for use from this catalogue and the pool and
// served reads in sources.
func (k Catalogue) Fit(ctx context.Context, use wire.CatalogUse, sources CatalogSources) wire.FitResult {
	c := k.c
	ids, listed := c.Uses[use.String()]
	if !listed || !use.Known() {
		return wire.FitResult{Outcome: wire.FitOutcomeInvalid, Entries: []wire.FitEntry{}}
	}
	if sources.Pool == nil || sources.Served == nil {
		return wire.FitResult{Outcome: wire.FitOutcomeUnavailable, Entries: []wire.FitEntry{}}
	}
	pool, err := sources.Pool(ctx)
	if err != nil || pool < 0 {
		return wire.FitResult{Outcome: wire.FitOutcomeUnavailable, Entries: []wire.FitEntry{}}
	}
	served, err := sources.Served(ctx, useProfile(use))
	if err != nil {
		return wire.FitResult{Outcome: wire.FitOutcomeUnavailable, Entries: []wire.FitEntry{}}
	}
	window := c.Context[use.String()]
	out := wire.FitResult{Outcome: wire.FitOutcomeFitted, CatalogVersion: c.Version, PoolBytes: pool, Entries: []wire.FitEntry{},
		PoolEvidence: poolEvidence(ctx, sources)}
	for _, id := range ids {
		e := c.entries[id]
		need, ok := e.needFor(window, e.slots())
		if !ok {
			continue
		}
		row := wire.FitEntry{Title: e.Title, Family: e.family, Fit: wire.FitNo, Availability: wire.AvailabilityDownload,
			DownloadBytes: e.SizeBytes, NeedBytes: need, Context: window, License: e.License, Source: e.Source, Digest: e.Digest}
		if need <= pool {
			row.Fit = wire.FitFits
		}
		if machine, ok := servedOn(served, e.family); ok {
			row.Availability, row.Machine, row.DownloadBytes = wire.AvailabilityServed, machine, 0
			if machine != "" {
				// A paired runtime's memory is its own; this pool says nothing about it.
				row.Fit = wire.FitFits
			}
		}
		out.Entries = append(out.Entries, row)
		if len(out.Entries) == 64 {
			break
		}
	}
	out.Pick, out.Smallest = localPick(out.Entries)
	return out
}

// localPick is the one pick rule for a fitted answer on this machine
// (first-run DECISION section 4; rulings 2026-11-24 generated-only-3, 9):
// pick is the index of the first entry in rank order that this machine serves
// or that fits here, and smallest the index of the entry this machine could
// run with the least need. An entry a paired runtime serves is neither: a
// remote candidate enters a selection only by the person's choice. Each is
// absent when there is none.
func localPick(entries []wire.FitEntry) (pick, smallest *int64) {
	for i, e := range entries {
		if e.Machine != "" {
			continue
		}
		at := int64(i)
		if smallest == nil || e.NeedBytes < entries[*smallest].NeedBytes {
			smallest = &at
		}
		if pick == nil && (e.Availability == wire.AvailabilityServed || e.Fit == wire.FitFits) {
			pick = &at
		}
	}
	return pick, smallest
}

// servedOn names where family is served: this computer ("") before any
// paired runtime, then the first paired runtime in Offer's order.
func servedOn(served []ServedFamily, family string) (string, bool) {
	machine, found := "", false
	for _, s := range served {
		if !modelidentity.Same(s.Family, family) && modelidentity.Family(s.Family) != family {
			continue
		}
		if s.Machine == "" {
			return "", true
		}
		if !found {
			machine, found = s.Machine, true
		}
	}
	return machine, found
}

// EnableCatalog serves abstraction.model/catalog@1 beside resolver@1 on this
// endpoint. policy authorizes each Fit for the rechecked caller like router@1
// Offer; wrap ErrPolicyUnavailable when the decision cannot be obtained.
// Configure it before Serve.
func (h *Host) EnableCatalog(sources CatalogSources, policy func(context.Context, *identity.Peer) error) error {
	h.lifecycle.Lock()
	defer h.lifecycle.Unlock()
	if h.serving || h.ctx.Err() != nil {
		return errors.New("model service: configure the catalogue before Serve")
	}
	if sources.Catalogue == nil || sources.Pool == nil || sources.Served == nil || policy == nil {
		return errors.New("model service: catalogue sources and policy required")
	}
	h.catalog = &catalogBinding{sources: sources, policy: policy}
	return nil
}

type catalogBinding struct {
	sources CatalogSources
	policy  func(context.Context, *identity.Peer) error
}

type catalogReceiver struct {
	host *Host
	call callerEvidence
	ctx  context.Context
	// check is how long each permission check of the call may take.
	check checkTime
}

func (r *catalogReceiver) authorizedCatalog() (*catalogBinding, wire.FitOutcome) {
	resolver := receiver{host: r.host, call: r.call, ctx: r.ctx, check: r.check}
	if !resolver.authorized() || r.call.Recheck() != nil {
		return nil, wire.FitOutcomeForbidden
	}
	r.host.lifecycle.Lock()
	binding := r.host.catalog
	r.host.lifecycle.Unlock()
	if binding == nil {
		return nil, wire.FitOutcomeUnavailable
	}
	peer, err := r.call.Peer()
	if err != nil {
		return nil, wire.FitOutcomeForbidden
	}
	check, stop := r.check.bound(r.ctx)
	defer stop()
	if err := binding.policy(check, peer); err != nil {
		if check.Err() != nil || errors.Is(err, ErrPolicyUnavailable) {
			return nil, wire.FitOutcomeUnavailable
		}
		return nil, wire.FitOutcomeForbidden
	}
	return binding, wire.FitOutcomeFitted
}

func (r *catalogReceiver) Fit(use wire.CatalogUse) (wire.FitResult, error) {
	binding, outcome := r.authorizedCatalog()
	if binding == nil {
		return wire.FitResult{Outcome: outcome, Entries: []wire.FitEntry{}}, nil
	}
	return FitCatalog(r.ctx, use, binding.sources), nil
}

func (r *catalogReceiver) FitRecipes(use wire.CatalogUse, width, height, frames int64) (wire.RecipeFitResult, error) {
	binding, outcome := r.authorizedCatalog()
	if binding == nil {
		return recipeFitRefusal(outcome), nil
	}
	return fitRecipes(r.ctx, use, RecipeShape{Width: width, Height: height, Frames: frames}, binding.sources), nil
}

// exchange answers one frame: catalog@1 when it is enabled, else resolver@1
// alone as before.
func (h *Host) exchange(ctx context.Context, call *listen.FramedCall) ([]byte, error) {
	// Each permission check takes at most the caller's timeout_ms; the
	// model's work keeps the call's context.
	check := callCheckTime(ctx, call.Frame)
	resolver := &wire.ModelResolverDispatcher{Handler: &receiver{host: h, call: call, ctx: ctx, check: check}}
	h.lifecycle.Lock()
	enabled := h.catalog != nil
	h.lifecycle.Unlock()
	if !enabled {
		return resolver.ExchangeFrameContext(listen.CallContext(call), call.Frame)
	}
	catalog := &wire.ModelCatalogDispatcher{Handler: &catalogReceiver{host: h, call: call, ctx: ctx, check: check}}
	return wire.ServeEndpointContext(listen.CallContext(call), call.Frame, "", "", resolver, catalog)
}
