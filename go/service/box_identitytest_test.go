//go:build oa_identitytest

package service

import (
	"context"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	identity "github.com/openabstractions/abstraction-identity"
	"github.com/openabstractions/abstraction-identity/identitytest"
	model "github.com/openabstractions/abstraction-model/go"
	wire "github.com/openabstractions/abstraction-model/go/abstraction/model/api"
)

// A boxed caller's Ollama reference is refused before Ollama's store is
// read: its revision steers the path the resolver opens, and the store lies
// outside the box's grants. The climb is refused to every caller, and the
// unboxed program still reaches the store's own models (box admission ruling §3 condition 3).
func TestBoxedCallerCannotSteerOllamaStoreRead(t *testing.T) {
	root := t.TempDir()
	store := filepath.Join(root, "ollama")
	outside := filepath.Join(root, "outside", "secret")
	if err := os.MkdirAll(filepath.Dir(outside), 0700); err != nil {
		t.Fatal(err)
	}
	digest := strings.Repeat("b", 64)
	if err := os.WriteFile(outside, []byte(`{"layers":[{"mediaType":"application/vnd.ollama.image.model","digest":"sha256:`+digest+`","size":3}]}`), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(store, "blobs"), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(store, "blobs", "sha256-"+digest), []byte("abc"), 0600); err != nil {
		t.Fatal(err)
	}
	// manifests/registry.ollama.ai/library/<repo>/<revision> climbs out of
	// the store to the file outside it.
	ref := wire.Ref{Registry: "ollama", Repo: "repo", Revision: filepath.Join("..", "..", "..", "..", "..", "outside", "secret")}
	image := subjectImage(t, filepath.Join(root, "app"))
	peers := identitytest.New(t,
		identitytest.Facts{User: identity.User{Kind: "windows", SID: "fixture-owner", Container: identity.Container{Kind: "appcontainer", ID: "S-1-15-2-1-2-3-4-5-6-7", Box: "app/0123456789abcdef"}}, Path: image},
		identitytest.Facts{User: identity.User{Kind: "windows", SID: "fixture-owner"}, Path: image})
	h := &Host{owner: "fixture-owner", registry: model.NewServiceRegistry(model.HF{BaseURL: "https://fixture.invalid", Client: &http.Client{Transport: subjectTransport(func(*http.Request) (*http.Response, error) { return nil, errors.New("offline fixture") })}}, model.Ollama{Root: store})}
	resolve := func(peer *identity.Peer, ref wire.Ref) wire.LookupOutcome {
		r := &receiver{host: h, call: &subjectCall{peer: peer}, ctx: context.Background()}
		result, err := r.Resolve(ref)
		if err != nil {
			t.Fatal(err)
		}
		return result.Outcome
	}
	if got := resolve(peers[0], ref); got != wire.LookupOutcomeForbidden {
		t.Fatalf("boxed Ollama lookup = %v, want forbidden", got)
	}
	// The climb is refused for every caller before any file opens; the
	// unboxed program's lookup of a model in the store still reads it: the
	// manifest parses and names a present blob, answered unsupported_mapping
	// because a store source is never portable.
	if got := resolve(peers[1], ref); got == wire.LookupOutcomeUnsupportedMapping {
		t.Fatal("an unboxed lookup climbed out of the store")
	}
	inside := filepath.Join(store, "manifests", "registry.ollama.ai", "library", "repo", "latest")
	if err := os.MkdirAll(filepath.Dir(inside), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(inside, []byte(`{"layers":[{"mediaType":"application/vnd.ollama.image.model","digest":"sha256:`+digest+`","size":3}]}`), 0600); err != nil {
		t.Fatal(err)
	}
	if got := resolve(peers[1], wire.Ref{Registry: "ollama", Repo: "repo", Revision: "latest"}); got != wire.LookupOutcomeUnsupportedMapping {
		t.Fatalf("unboxed Ollama lookup = %v, want unsupported_mapping", got)
	}
	// A registry answered from the network is the box's to ask.
	if got := resolve(peers[0], wire.Ref{Registry: "hf", Repo: "org/repo", Revision: "main"}); got == wire.LookupOutcomeForbidden {
		t.Fatal("boxed hf lookup refused")
	}
}
