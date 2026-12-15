package service

import (
	"fmt"
	"log/slog"
	"math"
	"slices"
	"sync"

	wire "github.com/openabstractions/abstraction-model/go/abstraction/model/api"
	modelidentity "github.com/openabstractions/abstraction-model/identity"
	"github.com/openabstractions/abstraction-storage/go/digest"
)

// useContext is the context length of each use (MODEL-K12).
var useContext = map[string]int64{
	wire.CatalogUseChat.String(): 32768,
	wire.CatalogUseCode.String(): 32768,
}

// Offer is one model an installed package offers, as the catalogue reads it:
// the package's models.json offer with its files and memory facts.
type Offer struct {
	Model   string
	Title   string
	License string
	// Chat says the offer serves chat; Fit ranks only those for chat and code.
	Chat bool
	// BaseModel names the Model of another offer of the same package that
	// this offer is a variant of.
	BaseModel string
	Files     []OfferFile
	// MaxContext, KVBytesPerToken, ConversationSlots and BaseBytes are the
	// offer's memory facts; zero means the offer states none.
	MaxContext        int64
	KVBytesPerToken   int64
	ConversationSlots int
	BaseBytes         int64
}

// OfferFile is one file of an offer: its name, pin and first source.
type OfferFile struct {
	Name    string
	Digest  string
	Size    int64
	Scheme  string
	Locator string
}

// Catalogue is the model catalogue composed from one package's offers. The
// zero Catalogue lists nothing.
type Catalogue struct {
	c catalog
}

// NewCatalogue composes the catalogue from the offers of the package named
// pkg at version, in the package's order. Fit ranks for chat and code each
// chat offer that is no variant of another offer of the package. An offer
// whose files carry no sha256 pin and size, or whose numbers are out of
// range, is left out with one log line. Its version is CatalogVersion's.
func NewCatalogue(pkg, version string, offers []Offer) Catalogue {
	c := catalog{Version: CatalogVersion(pkg, version), Context: map[string]int64{}, Uses: map[string][]string{}, entries: map[string]catalogEntry{}}
	for use, window := range useContext {
		c.Context[use] = window
	}
	names := map[string]bool{}
	for _, o := range offers {
		names[o.Model] = true
	}
	var ranked []string
	for _, o := range offers {
		e, err := offerEntry(o)
		if err != nil || c.entries[o.Model].Digest != "" {
			if err == nil {
				err = fmt.Errorf("the model %s is offered twice", o.Model)
			}
			slog.Warn("model catalogue: a package offer left out", "package", pkg, "model", o.Model, "error", err)
			continue
		}
		c.entries[o.Model] = e
		if o.BaseModel != "" && !names[o.BaseModel] {
			slog.Warn("model catalogue: an offer names a base the package does not offer", "package", pkg, "model", o.Model, "base", o.BaseModel)
		}
		if o.Chat && (o.BaseModel == "" || !names[o.BaseModel]) {
			ranked = append(ranked, o.Model)
		}
	}
	for _, o := range offers {
		e, ok := c.entries[o.Model]
		if !ok || o.BaseModel == "" {
			continue
		}
		if base, ok := c.entries[o.BaseModel]; ok {
			e.base = base.family
			c.entries[o.Model] = e
		}
	}
	for use := range useContext {
		c.Uses[use] = slices.Clone(ranked)
	}
	return Catalogue{c: c}
}

// absentLogged holds the offers whose absent numbers were logged once.
var absentLogged sync.Map

// maxCatalogVersion is the most bytes FitResult.catalog_version holds.
const maxCatalogVersion = 32

// CatalogVersion is the catalogue version of the package pkg at version:
// pkg@version, or the version alone when that is longer than a catalogue
// version holds, cut to fit.
func CatalogVersion(pkg, version string) string {
	if v := pkg + "@" + version; len(v) <= maxCatalogVersion {
		return v
	}
	if len(version) > maxCatalogVersion {
		return version[:maxCatalogVersion]
	}
	return version
}

// offerEntry is the catalogue entry of one offer. Its digest is the first
// file's and its size all files' together. An absent number is zero; a stated
// number out of range refuses the offer.
func offerEntry(o Offer) (catalogEntry, error) {
	if o.Model == "" || len(o.Files) == 0 {
		return catalogEntry{}, fmt.Errorf("it names no model or files")
	}
	if o.KVBytesPerToken < 0 || o.BaseBytes < 0 || o.MaxContext < 0 || o.ConversationSlots < 0 || o.ConversationSlots > maxConversationSlots {
		return catalogEntry{}, fmt.Errorf("its memory facts are out of range")
	}
	var size int64
	for _, f := range o.Files {
		if !digest.Valid(f.Digest) || f.Size <= 0 || f.Size > math.MaxInt64-size {
			return catalogEntry{}, fmt.Errorf("its file %s has no sha256 pin and size", f.Name)
		}
		size += f.Size
	}
	if _, logged := absentLogged.LoadOrStore(o.Model, true); !logged && (o.KVBytesPerToken == 0 || o.BaseBytes == 0) {
		slog.Info("model catalogue: an offer states no cache size or startup residual; each absent number adds zero", "model", o.Model)
	}
	first := o.Files[0]
	return catalogEntry{Title: o.Title, Source: wire.Ref{Registry: first.Scheme, Repo: first.Locator}, Digest: first.Digest, SizeBytes: size,
		KVBytesPerToken: o.KVBytesPerToken, StartupResidualBytes: o.BaseBytes, TrainedContext: o.MaxContext,
		ConversationSlots: o.ConversationSlots, License: o.License, family: modelidentity.Family(first.Name)}, nil
}

// Empty reports a catalogue that lists no offer.
func (k Catalogue) Empty() bool { return len(k.c.entries) == 0 }
