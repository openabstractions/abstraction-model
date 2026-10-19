package service

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	wire "github.com/openabstractions/abstraction-model/go/abstraction/model/api"
)

// withRepresentations is the compiled catalogue with reps on the rung 1
// entry.
func withRepresentations(t *testing.T, reps string) []byte {
	t.Helper()
	var document map[string]json.RawMessage
	if err := json.Unmarshal(catalogDocument, &document); err != nil {
		t.Fatal(err)
	}
	var entries map[string]map[string]json.RawMessage
	if err := json.Unmarshal(document["entries"], &entries); err != nil {
		t.Fatal(err)
	}
	entry := entries["qwen3.6-35b-a3b"]
	reps = strings.ReplaceAll(reps, "$D", strings.Trim(string(entry["digest"]), `"`))
	reps = strings.ReplaceAll(reps, "$S", string(entry["size_bytes"]))
	entry["representations"] = json.RawMessage(reps)
	document["entries"], _ = json.Marshal(entries)
	raw, _ := json.Marshal(document)
	return raw
}

const otherDigest = "sha256:2222222222222222222222222222222222222222222222222222222222222222"

// MODEL-K13: a catalogue entry may list the plain file and an oa-archive
// representation of it, and Fit answers them beside the entry's one digest.
// The compiled catalogue lists none, and Fit then answers none.
func TestFitAnswersRepresentations(t *testing.T) {
	saved := catalogDocument
	t.Cleanup(func() { catalogDocument = saved })
	if got := FitCatalog(context.Background(), wire.CatalogUseCode, fitSources(rungOneNeed)); len(got.Entries[0].Representations) != 0 {
		t.Fatalf("the compiled catalogue answered %+v", got.Entries[0].Representations)
	}
	catalogDocument = withRepresentations(t, `[{"kind":"plain","digest":"$D","size":$S},
		{"kind":"oa-archive","digest":"`+otherDigest+`","size":1000,"entry":"model.gguf","encodings":["exp-huffman-v1"]}]`)
	got := FitCatalog(context.Background(), wire.CatalogUseCode, fitSources(rungOneNeed))
	first := got.Entries[0]
	if got.Outcome != wire.FitOutcomeFitted || len(first.Representations) != 2 {
		t.Fatalf("fit = %+v", got)
	}
	plain, archive := first.Representations[0], first.Representations[1]
	if plain.Kind != wire.RepresentationKindPlain || plain.Digest != first.Digest || plain.Size != first.DownloadBytes ||
		archive.Kind != wire.RepresentationKindOAArchive || archive.Digest != otherDigest || archive.Entry != "model.gguf" {
		t.Fatalf("representations %+v", first.Representations)
	}
	// The entry's digest stays the decoded file's.
	if first.Digest == otherDigest {
		t.Fatal("the entry names the archive")
	}
	wireBytes := wire.EncodeFitResult(&got)
	back, err := wire.DecodeFitResult(wireBytes)
	if err != nil || len(back.Entries[0].Representations) != 2 {
		t.Fatalf("round trip: %v", err)
	}
}

// MODEL-K13: a catalogue whose representations break the rule does not
// parse. The generated Representation codec reads each one and refuses a
// repeated member.
func TestCatalogueRefusesRepresentationsOutOfBounds(t *testing.T) {
	for name, reps := range map[string]string{
		"plain of another digest": `[{"kind":"plain","digest":"` + otherDigest + `","size":$S}]`,
		"plain of another size":   `[{"kind":"plain","digest":"$D","size":1}]`,
		"archive of the object":   `[{"kind":"oa-archive","digest":"$D","size":5,"entry":"m.gguf","encodings":["exp-huffman-v1"]}]`,
		"archive with no entry":   `[{"kind":"oa-archive","digest":"` + otherDigest + `","size":5,"encodings":["exp-huffman-v1"]}]`,
		"archive entry escapes":   `[{"kind":"oa-archive","digest":"` + otherDigest + `","size":5,"entry":"../m.gguf","encodings":["exp-huffman-v1"]}]`,
		"unknown encoding":        `[{"kind":"oa-archive","digest":"` + otherDigest + `","size":5,"entry":"m.gguf","encodings":["deflate"]}]`,
		"unknown kind":            `[{"kind":"delta","digest":"` + otherDigest + `","size":5}]`,
		"repeated member":         `[{"kind":"plain","kind":"plain","digest":"$D","size":$S}]`,
		"five":                    `[{"kind":"plain","digest":"$D","size":$S},{"kind":"plain","digest":"$D","size":$S},{"kind":"plain","digest":"$D","size":$S},{"kind":"plain","digest":"$D","size":$S},{"kind":"plain","digest":"$D","size":$S}]`,
	} {
		if _, err := parseCatalog(withRepresentations(t, reps)); err == nil {
			t.Errorf("%s parsed", name)
		}
	}
}
