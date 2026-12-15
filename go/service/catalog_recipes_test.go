package service

import (
	"bytes"
	"context"
	"errors"
	"reflect"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/openabstractions/abstraction-identity"
	wire "github.com/openabstractions/abstraction-model/go/abstraction/model/api"
	client "github.com/openabstractions/abstraction-model/go/abstraction/model/api"
)

func TestFitRecipesThroughCatalogue(t *testing.T) {
	ctx := t.Context()
	const peak int64 = 70
	files := []RecipeFile{
		{Digest: "sha256:" + strings.Repeat("a", 64), Size: 31},
		{Digest: "sha256:" + strings.Repeat("b", 64), Size: 20},
	}
	exactSeconds := int64(903)
	shape := RecipeShape{Width: 1280, Height: 704, Frames: 121}
	for _, tc := range []struct {
		name       string
		pool       int64
		fit        wire.Fit
		present    map[string]bool
		seconds    *int64
		frames     int64
		denied     bool
		unreadable bool
		pick       bool
		complete   bool
		bytes      int64
	}{
		{name: "complete measured", pool: peak, fit: wire.FitFits, present: map[string]bool{files[0].Digest: true, files[1].Digest: true}, seconds: &exactSeconds, frames: 121, pick: true, complete: true},
		{name: "missing member unknown time", pool: peak, fit: wire.FitFits, present: map[string]bool{files[0].Digest: true}, frames: 97, pick: true, bytes: 51},
		{name: "complete too large", pool: peak - 1, fit: wire.FitNo, present: map[string]bool{files[0].Digest: true, files[1].Digest: true}, complete: true},
		{name: "denied before inventory", denied: true},
		{name: "inventory unavailable", unreadable: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			sources := fitSources(tc.pool, ServedFamily{Family: "ltx-2.5", Machine: "paired"})
			sources.Recipes = RecipeSources{
				Rank: func(context.Context, wire.CatalogUse) (string, []string) { return "sd@1", []string{"ltx-2.5"} },
				Lookup: func(name string) (Recipe, bool) {
					return Recipe{Title: "Fixture recipe", NeedBytes: peak, Files: files,
						Presets: []RecipePreset{{Shape: shape, Seconds: exactSeconds}}}, name == "ltx-2.5"
				},
				Present: func(_ context.Context, pins []string) (map[string]bool, error) {
					if tc.denied {
						t.Error("an unauthorized caller reached Inventory")
					}
					if !reflect.DeepEqual(pins, []string{files[0].Digest, files[1].Digest}) {
						t.Errorf("unexpected catalogue pins: %v", pins)
					}
					if tc.unreadable {
						return nil, errors.New("inventory unavailable")
					}
					return tc.present, nil
				},
			}
			policy := func(context.Context, *identity.Peer) error {
				if tc.denied {
					return errors.New("inventory read forbidden")
				}
				return nil
			}
			c := catalogHost(t, sources, policy)
			got, err := c.WithContext(ctx).FitRecipes(client.CatalogUseVideo, shape.Width, shape.Height, tc.frames)
			if err != nil {
				t.Fatal(err)
			}
			switch {
			case tc.denied:
				if got.Outcome != wire.FitOutcomeForbidden || len(got.Recipes) != 0 || got.Pick != nil {
					t.Fatalf("forbidden FitRecipes: %+v", got)
				}
				return
			case tc.unreadable:
				if got.Outcome != wire.FitOutcomeUnavailable || len(got.Recipes) != 0 || got.Pick != nil {
					t.Fatalf("unavailable FitRecipes: %+v", got)
				}
				return
			}
			if got.Outcome != wire.FitOutcomeFitted || len(got.Recipes) != 1 || got.PoolBytes != tc.pool ||
				(tc.pick && (got.Pick == nil || *got.Pick != 0)) || (!tc.pick && got.Pick != nil) {
				t.Fatalf("FitRecipes: %+v", got)
			}
			row := got.Recipes[0]
			if row.Recipe != "ltx-2.5" || row.Fit != tc.fit || row.Availability != wire.AvailabilityServed ||
				row.NeedBytes != peak || row.Complete != tc.complete || row.DownloadBytes != tc.bytes ||
				!reflect.DeepEqual(row.EstimateSeconds, tc.seconds) {
				t.Fatalf("recipe: %+v, estimate %v", row, row.EstimateSeconds)
			}
			old, err := c.WithContext(ctx).Fit(client.CatalogUseVideo)
			if err != nil || old.Outcome != wire.FitOutcomeInvalid || len(old.Entries) != 0 {
				t.Fatalf("one-file video catalogue changed: %+v, %v", old, err)
			}
		})
	}
}

func TestRecipePickUsesCompletenessBeforeDownload(t *testing.T) {
	rows := []wire.RecipeFit{
		{Fit: wire.FitNo, Complete: true},
		{Fit: wire.FitFits},
		{Fit: wire.FitSlow, Complete: true},
		{Fit: wire.FitFits, Complete: true},
		{Fit: wire.FitFits, Complete: true},
	}
	for _, tc := range []struct {
		length int
		pick   int64
	}{{5, 3}, {3, 2}, {2, 1}} {
		if got := recipePick(rows[:tc.length]); got == nil || *got != tc.pick {
			t.Fatalf("recipe pick %v for %+v, want %d", got, rows[:tc.length], tc.pick)
		}
	}
	if got := recipePick(rows[:1]); got != nil {
		t.Fatalf("recipe that does not fit was picked: %d", *got)
	}
}

func TestFitRecipesRejectsArbitraryDigestBeforeInventory(t *testing.T) {
	sources := fitSources(1 << 40)
	var evaluated atomic.Bool
	allowed := "sha256:" + strings.Repeat("a", 64)
	sources.Recipes = RecipeSources{
		Rank: func(context.Context, wire.CatalogUse) (string, []string) { return "sd@1", []string{"ltx-2.5"} },
		Lookup: func(string) (Recipe, bool) {
			evaluated.Store(true)
			return Recipe{Title: "Fixture recipe", NeedBytes: 10, Files: []RecipeFile{{Digest: allowed, Size: 1}}}, true
		},
		Present: func(context.Context, []string) (map[string]bool, error) {
			evaluated.Store(true)
			return map[string]bool{allowed: true}, nil
		},
	}
	native := catalogHostTransport(t, sources, func(context.Context, *identity.Peer) error { return nil })
	probe := recipeFrameProbe(func(frame []byte) ([]byte, error) {
		member := []byte(`"frames"`)
		if !bytes.Contains(frame, member) {
			return nil, errors.New("test request did not encode its frame count")
		}
		request := bytes.Replace(frame, member, []byte(`"digest":"sha256:`+strings.Repeat("b", 64)+`","frames"`), 1)
		return native.ExchangeFrameContext(t.Context(), request)
	})
	if _, err := wire.NewModelCatalogClient(probe).FitRecipes(wire.CatalogUseVideo, 1280, 704, 121); err == nil || !strings.Contains(err.Error(), "unknown_field") {
		t.Fatalf("arbitrary digest request error = %v", err)
	}
	if evaluated.Load() {
		t.Fatal("an unruled digest selector reached the catalogue or Storage inventory")
	}
}

type recipeFrameProbe func([]byte) ([]byte, error)

func (f recipeFrameProbe) ExchangeFrame(frame []byte) ([]byte, error) { return f(frame) }
