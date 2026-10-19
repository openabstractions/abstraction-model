package service

import (
	"context"
	"testing"

	wire "github.com/openabstractions/abstraction-model/go/abstraction/model/api"
)

// One pick rule (architect review 25; rulings 2026-11-24 generated-only-3, 9):
// a paired runtime serving the strongest entry makes it neither the pick nor
// the smallest local need; the pick is the first entry this computer serves or
// fits, and each index is absent when there is none.
func TestLocalPickSkipsAPairedEntryRankedFirst(t *testing.T) {
	entries := []wire.FitEntry{
		{Title: "Paired", Family: "big", Fit: wire.FitNo, Availability: wire.AvailabilityServed, Machine: "studio", NeedBytes: 1},
		{Title: "Too big", Family: "large", Fit: wire.FitNo, Availability: wire.AvailabilityDownload, NeedBytes: 60e9},
		{Title: "Middle", Family: "middle", Fit: wire.FitFits, Availability: wire.AvailabilityDownload, NeedBytes: 25e9},
		{Title: "Small", Family: "small", Fit: wire.FitFits, Availability: wire.AvailabilityDownload, NeedBytes: 6e9},
	}
	if pick, smallest := localPick(entries); pick == nil || *pick != 2 || smallest == nil || *smallest != 3 {
		t.Fatalf("pick %v smallest %v", pick, smallest)
	}
	entries[1].Availability = wire.AvailabilityServed
	if pick, _ := localPick(entries); pick == nil || *pick != 1 {
		t.Fatalf("served here = %v", pick)
	}
	if pick, smallest := localPick(entries[:1]); pick != nil || smallest != nil {
		t.Fatalf("paired only = %v %v", pick, smallest)
	}
}

// Fit carries the pick on a fitted answer and leaves both indexes absent on
// every other outcome.
func TestFitCarriesThePick(t *testing.T) {
	ctx := context.Background()
	got := FitCatalog(ctx, wire.CatalogUseCode, fitSources(rungOneNeed))
	if got.Pick == nil || *got.Pick != 0 || got.Smallest == nil {
		t.Fatalf("fitted pick %v smallest %v", got.Pick, got.Smallest)
	}
	refused := FitCatalog(ctx, wire.CatalogUseVision, fitSources(1<<40))
	if refused.Pick != nil || refused.Smallest != nil {
		t.Fatalf("refused pick %v smallest %v", refused.Pick, refused.Smallest)
	}
}
