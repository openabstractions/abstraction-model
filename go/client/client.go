// Package client binds an explicitly selected model lookup service endpoint.
package client

import (
	"context"
	"encoding/hex"
	"errors"
	"github.com/openabstractions/abstraction-identity/listen"
	wire "github.com/openabstractions/abstraction-model/go/abstraction/model/api"
	"net/url"
	"strings"
	"time"
)

type Ref = wire.Ref
type LookupResult = wire.LookupResult
type FitResult = wire.FitResult
type RecipeFitResult = wire.RecipeFitResult
type Client struct{ transport listen.FrameClient }

// NewWithTransport retains the caller's endpoint, server trust and waiting limits.
func NewWithTransport(transport listen.FrameClient) *Client {
	return &Client{transport: transport.WithDefaults(5*time.Second, 1<<20)}
}
func (c *Client) Resolve(ref Ref) (LookupResult, error) {
	return c.ResolveContext(context.Background(), ref)
}

// ResolveContext retains no context between calls. Waiting cancellation does not
// classify a registry lookup as permanent and does not submit or cancel work.
func (c *Client) ResolveContext(ctx context.Context, ref Ref) (LookupResult, error) {
	if err := ctx.Err(); err != nil {
		return LookupResult{}, err
	}
	r, e := wire.NewModelResolverClient(c.transport.WithContext(ctx)).Resolve(ref)
	if e != nil {
		return LookupResult{}, e
	}
	if !validResult(r) {
		return LookupResult{}, errors.New("model: inconsistent lookup result")
	}
	return r, nil
}

// Fit ranks the compiled-in model catalogue for use on this machine
// (abstraction.model/catalog@1). It reads no weight file and changes nothing.
func (c *Client) Fit(use CatalogUse) (FitResult, error) {
	return c.FitContext(context.Background(), use)
}

// FitContext retains no context between calls.
func (c *Client) FitContext(ctx context.Context, use CatalogUse) (FitResult, error) {
	if err := ctx.Err(); err != nil {
		return FitResult{}, err
	}
	r, e := wire.NewModelCatalogClient(c.transport.WithContext(ctx)).Fit(use)
	if e != nil {
		return FitResult{}, e
	}
	if r.Outcome != FitOutcomeFitted && (r.CatalogVersion != "" || r.PoolBytes != 0 || len(r.Entries) != 0) {
		return FitResult{}, errors.New("model: inconsistent fit result")
	}
	return r, nil
}

// FitRecipes ranks whole-task recipes for the selected use.
func (c *Client) FitRecipes(use CatalogUse, width, height, frames int64) (RecipeFitResult, error) {
	return c.FitRecipesContext(context.Background(), use, width, height, frames)
}

// FitRecipesContext retains the caller's wait budget for this ranking.
func (c *Client) FitRecipesContext(ctx context.Context, use CatalogUse, width, height, frames int64) (RecipeFitResult, error) {
	if err := ctx.Err(); err != nil {
		return RecipeFitResult{}, err
	}
	r, err := wire.NewModelCatalogClient(c.transport.WithContext(ctx)).FitRecipes(use, width, height, frames)
	if err != nil {
		return RecipeFitResult{}, err
	}
	if r.Outcome != FitOutcomeFitted && (r.CatalogVersion != "" || r.PoolBytes != 0 || len(r.Recipes) != 0 || r.Pick != nil) ||
		r.Pick != nil && (*r.Pick < 0 || *r.Pick >= int64(len(r.Recipes))) {
		return RecipeFitResult{}, errors.New("model: inconsistent recipe fit result")
	}
	return r, nil
}

// Request content is checked after the generated RPC outcome/presence check.
func validResult(r LookupResult) bool {
	if r.Request == nil {
		return true
	}
	v := r.Request
	digest, e := hex.DecodeString(strings.TrimPrefix(v.Artifact.Digest, "sha256:"))
	if e != nil || !strings.HasPrefix(v.Artifact.Digest, "sha256:") || len(digest) != 32 || v.Artifact.Size < 0 || len(v.Sources) == 0 {
		return false
	}
	for _, s := range v.Sources {
		u, e := url.Parse(s.Locator)
		if e != nil || u.Host == "" || u.User != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Scheme != s.Scheme {
			return false
		}
	}
	return true
}
