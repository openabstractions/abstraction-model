package model

import (
	"fmt"
	"strings"
)

// Ref names a model. It is not a URL, for the same reason a download source is
// not a URL: one reference can be satisfied from several places, and the
// reference itself has structure a URL cannot carry.
//
//	hf://acme/Tiny-0.5B-Instruct-GGUF                  latest revision, any gguf
//	hf://acme/Tiny-0.5B-Instruct-GGUF#Q4_K_M           pick a quantisation
//	hf://org/repo@41ba88dbac95fed2528c92514c131d73eb5a174b   pin a revision
//	<store>://tiny:0.5b                                a model a foreign store already holds
//
// Pinning matters more than it looks. C3 recorded an engine writing a file whose
// size matched nothing at `main` in the repo it claimed to come from — a moving
// tag and a filename are not an identity, which is the whole reason this layer
// insists on a digest before transferring anything.
type Ref struct {
	Registry string // "hf", the foreign store scheme, or a registered provider's scheme
	Repo     string // "org/name" for hf, "name" for the foreign store, opaque locator otherwise
	Revision string // git revision for hf, tag for the foreign store; empty means default
	Quant    string // "Q4_K_M"; hf only; empty means any
	File     string // an explicit filename, when the caller knows it
	// Credential names a credential the resolving service applies to its
	// registry requests and puts on every source; a name, never a secret.
	Credential string
}

func (r Ref) String() string {
	switch r.Registry {
	case "hf":
		s := "hf://" + r.Repo
		if r.Revision != "" {
			s += "@" + r.Revision
		}
		if r.File != "" {
			s += "/" + r.File
		} else if r.Quant != "" {
			s += "#" + r.Quant
		}
		return s
	case foreignStoreScheme:
		s := foreignStoreScheme + "://" + r.Repo
		if r.Revision != "" {
			s += ":" + r.Revision
		}
		return s
	}
	if r.Registry != "" {
		return r.Registry + "://" + r.Repo
	}
	return r.Repo
}

// ParseRef reads an HF or foreign-store reference. Registry.Resolve also accepts
// registered providers' schemes, leaving their locator syntax to the provider.
func ParseRef(s string) (Ref, error) {
	s = strings.TrimSpace(s)
	scheme, rest, ok := strings.Cut(s, "://")
	if !ok {
		return Ref{}, fmt.Errorf("model: %q has no scheme; try hf://org/repo or ollama://name:tag", s)
	}
	switch scheme {
	case "hf":
		return parseHF(rest)
	case foreignStoreScheme:
		return parseOllama(rest)
	default:
		return Ref{}, fmt.Errorf("model: unsupported scheme %q", scheme)
	}
}

// parseHF reads org/repo[@revision][/file.gguf | #quant].
//
// The file form wins over the quant form when both could apply, because naming a
// file is the caller being specific and a quant is the caller being approximate.
func parseHF(rest string) (Ref, error) {
	r := Ref{Registry: "hf"}

	if i := strings.IndexByte(rest, '#'); i >= 0 {
		r.Quant = rest[i+1:]
		rest = rest[:i]
	}
	if i := strings.IndexByte(rest, '@'); i >= 0 {
		after := rest[i+1:]
		rest = rest[:i]
		// A revision may be followed by an explicit file path.
		if j := strings.IndexByte(after, '/'); j >= 0 {
			r.Revision, r.File = after[:j], after[j+1:]
		} else {
			r.Revision = after
		}
	}

	parts := strings.Split(rest, "/")
	switch {
	case len(parts) < 2:
		return Ref{}, fmt.Errorf("model: hf reference %q needs org/repo", rest)
	case len(parts) == 2:
		r.Repo = parts[0] + "/" + parts[1]
	default:
		// org/repo/some/file.gguf — anything past the second segment is a path
		// inside the repo.
		r.Repo = parts[0] + "/" + parts[1]
		if r.File == "" {
			r.File = strings.Join(parts[2:], "/")
		}
	}
	if r.Repo == "/" || strings.HasPrefix(r.Repo, "/") || strings.HasSuffix(r.Repo, "/") {
		return Ref{}, fmt.Errorf("model: hf reference %q needs org/repo", rest)
	}
	return r, nil
}
