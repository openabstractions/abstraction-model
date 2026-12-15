package model

import (
	"context"
	"strings"
	"testing"
)

// A reference without a file name picks among the formats installed packages
// read: one safetensors file is picked, files of two formats ask for the
// file name, and with no installed package known GGUF alone counts.
func TestHFPicksAmongTheFormatsInstalledPackagesRead(t *testing.T) {
	srv := hfServer(t, hfModel{Siblings: []hfFile{
		{Rfilename: "model.safetensors", LFS: &hfLFS{SHA256: strings.Repeat("aa", 32)}},
		{Rfilename: "model-Q4_K_M.gguf", LFS: &hfLFS{SHA256: strings.Repeat("bb", 32)}},
	}})
	ref := Ref{Registry: "hf", Repo: "org/repo"}
	resolve := func(formats []string) (string, error) {
		spec, err := HF{BaseURL: srv.URL, Formats: func() []string { return formats }}.Resolve(context.Background(), ref)
		return spec.Artifact.Digest, err
	}
	if got, err := resolve([]string{"safetensors"}); err != nil || got != "sha256:"+strings.Repeat("aa", 32) {
		t.Fatalf("a package that reads safetensors: %q %v", got, err)
	}
	if _, err := resolve([]string{"gguf", "safetensors"}); err == nil || !strings.Contains(err.Error(), "say which") {
		t.Fatalf("two formats did not ask for the file name: %v", err)
	}
	if got, err := resolve(nil); err != nil || got != "sha256:"+strings.Repeat("bb", 32) {
		t.Fatalf("with no installed package known: %q %v", got, err)
	}
}
