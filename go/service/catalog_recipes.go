package service

import (
	"context"
	"math"

	wire "github.com/openabstractions/abstraction-model/go/abstraction/model/api"
	"github.com/openabstractions/abstraction-storage/go/digest"
)

// RecipeSources bind the release names to facts from the recipe owner and to
// the account's Storage inventory. Present only answers for requested pins.
type RecipeSources struct {
	// Rank names the recipes of a use, strongest first: the offers of the
	// package that makes the use.
	Rank    func(ctx context.Context, use wire.CatalogUse) (version string, names []string)
	Lookup  func(name string) (Recipe, bool)
	Present func(context.Context, []string) (map[string]bool, error)
}

// Recipe carries the facts the reviewed model set declares about one task.
type Recipe struct {
	Title     string
	NeedBytes int64
	Files     []RecipeFile
	Presets   []RecipePreset
}

type RecipeFile struct {
	Digest string
	Size   int64
}

type RecipeShape struct {
	Width  int64
	Height int64
	Frames int64
}

type RecipePreset struct {
	Shape   RecipeShape
	Seconds int64
}

func recipeFitRefusal(outcome wire.FitOutcome) wire.RecipeFitResult {
	return wire.RecipeFitResult{Outcome: outcome, Recipes: []wire.RecipeFit{}}
}

func fitRecipes(ctx context.Context, use wire.CatalogUse, shape RecipeShape, sources CatalogSources) wire.RecipeFitResult {
	if !use.Known() {
		return recipeFitRefusal(wire.FitOutcomeInvalid)
	}
	unavailable := recipeFitRefusal(wire.FitOutcomeUnavailable)
	if sources.Pool == nil || sources.Served == nil || sources.Recipes.Rank == nil || sources.Recipes.Lookup == nil || sources.Recipes.Present == nil {
		return unavailable
	}
	version, names := sources.Recipes.Rank(ctx, use)
	if len(names) == 0 || len(names) > 64 {
		return recipeFitRefusal(wire.FitOutcomeInvalid)
	}
	pool, err := sources.Pool(ctx)
	if err != nil || pool < 0 {
		return unavailable
	}
	served, err := sources.Served(ctx, useProfile(use))
	if err != nil {
		return unavailable
	}
	out := wire.RecipeFitResult{Outcome: wire.FitOutcomeFitted, CatalogVersion: version, PoolBytes: pool,
		PoolEvidence: poolEvidence(ctx, sources)}
	var pins []string
	seen := make(map[string]bool)
	recipes := make([]Recipe, 0, len(names))
	for _, name := range names {
		recipe, ok := sources.Recipes.Lookup(name)
		if !ok || recipe.Title == "" || len(recipe.Title) > 64 || recipe.NeedBytes <= 0 || len(recipe.Files) == 0 {
			return unavailable
		}
		row := wire.RecipeFit{Recipe: name, Title: recipe.Title, Fit: wire.FitNo, NeedBytes: recipe.NeedBytes, Availability: wire.AvailabilityDownload}
		if recipe.NeedBytes <= pool {
			row.Fit = wire.FitFits
		}
		if _, ok := servedOn(served, name); ok {
			row.Availability = wire.AvailabilityServed
		}
		for _, file := range recipe.Files {
			if !digest.Valid(file.Digest) || file.Size <= 0 || file.Size > math.MaxInt64-row.DownloadBytes {
				return unavailable
			}
			row.DownloadBytes += file.Size
			if !seen[file.Digest] {
				pins = append(pins, file.Digest)
				seen[file.Digest] = true
			}
		}
		if shape.Width > 0 && shape.Height > 0 && shape.Frames > 0 {
			for _, preset := range recipe.Presets {
				if preset.Shape == shape && preset.Seconds > 0 {
					row.EstimateSeconds = &preset.Seconds
					break
				}
			}
		}
		out.Recipes = append(out.Recipes, row)
		recipes = append(recipes, recipe)
	}
	present, err := sources.Recipes.Present(ctx, pins)
	if err != nil || ctx.Err() != nil {
		return unavailable
	}
	for i, recipe := range recipes {
		row := &out.Recipes[i]
		row.Complete = true
		for _, file := range recipe.Files {
			if !present[file.Digest] {
				row.Complete = false
				break
			}
		}
		if row.Complete {
			row.DownloadBytes = 0
		}
	}
	out.Pick = recipePick(out.Recipes)
	return out
}

func recipePick(rows []wire.RecipeFit) *int64 {
	var slow, fits *int64
	for i, row := range rows {
		at := int64(i)
		switch row.Fit {
		case wire.FitFits:
			if row.Complete {
				return &at
			}
			if fits == nil {
				fits = &at
			}
		case wire.FitSlow:
			if row.Complete && slow == nil {
				slow = &at
			}
		}
	}
	if slow != nil {
		return slow
	}
	return fits
}
