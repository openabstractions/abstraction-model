# abstraction-model

*For applications that name a model and need its exact files.*

Resolve a model name from Hugging Face, Ollama, LM Studio or another registry
to one exact set of files, each with a digest a download can verify, and tell
whether two differently-named models are the same one. A [`family`](https://openabstractions.github.io/reference.html#concept-model.family-identity) is what
two names for the same weights must agree on before one of them can answer
for the other. The resolver understands revisions, published digests,
quantization and family aliases.

**What's new here:** A model name resolves to exact, verifiable files, and two
names for the same model resolve to one descriptor (family, quantisation,
format), so the copy Ollama, LM Studio or the Hugging Face cache already holds
is recognised as the same model.

This layer owns naming. Below it,
[`download`](https://github.com/openabstractions/abstraction-download) moves
bytes and refuses anything whose digest is wrong, and
[`job`](https://github.com/openabstractions/abstraction-job) makes the work
outlive the process that asked for it.

## Start

Install the runtime first: https://openabstractions.org/adopt.html

    go get github.com/openabstractions/abstraction-model/go@v0.8.0 github.com/openabstractions/abstraction-facade/go@v0.8.0

Applications select `abstraction.model/resolver@1` through the facade and
call the typed resolver. A [model reference](https://openabstractions.github.io/reference.html#concept-model.ref) names the registry
and repository, with optional revision, quantization, file and credential selectors:

```go
import (
	facade "github.com/openabstractions/abstraction-facade/go/client"
	model "github.com/openabstractions/abstraction-model/go/client"
)

machine := facade.Discover()
resolver, err := machine.ResolveModelResolver(ctx, facade.Requirements{Scope: facade.ScopeLocal})
// Handle err before using resolver.
result, err := resolver.Resolve(model.Ref{Registry: "hf", Repo: "bartowski/Qwen2.5-0.5B-Instruct-GGUF", Quant: "IQ2_M"})
```

`result.Outcome` is `resolved` exactly when `result.Request` carries a
complete, verifiable download request; every other outcome explains why not.
[CONTRACT.md](CONTRACT.md) describes waiting, authorization and unsupported
native mappings. Whether to adopt this at all, and what it costs:
[Adopting](CONTRIBUTING.md#adopting).

Without the runtime, `ResolveModelResolver` fails with a typed resolution
error; nothing falls back to a local scan. `modelget`, below, needs no
runtime: it runs its own deprecated in-process resolver (`model.NewRegistry`,
`model.Default`).

```
$ modelget where ollama://qwen2.5:0.5b
digest  sha256:c5396e06af294bd101b30dce59131a76d2b773e76950acc870eda801d3ab0515
size    379.4 MiB
local   %USERPROFILE%\.ollama\models\blobs\sha256-c5396e06...  (ollama)

these exact bytes are already on this machine 1 time(s).
fetching this would cost nothing but a copy.
```

### Which catalogue model fits this computer

`abstraction.model/catalog@1` ranks the release's catalogue for one use
(`chat`, `code`, `vision`, `embed`, `image` or `video`) against this computer's
memory pool and what the router already serves. It reads no weight file, asks no
registry and changes nothing. The caller needs the router's `inventory.read`
right. The result's `Pick` is the index of this computer's pick: the first
entry in rank order that this computer serves or that fits here. `Smallest`
is the entry this computer could run with the least need. An entry that a
paired machine serves is neither, and each is absent when there is none.

```go
package main

import (
	"context"
	"fmt"
	"log"

	facade "github.com/openabstractions/abstraction-facade/go/client"
	model "github.com/openabstractions/abstraction-model/go/client"
)

func main() {
	ctx := context.Background()
	catalog, err := facade.Discover().ResolveModelCatalog(ctx, facade.Requirements{Scope: facade.ScopeLocal})
	if err != nil {
		log.Fatal(err)
	}
	result, err := catalog.FitContext(ctx, model.CatalogUseCode)
	if err != nil {
		log.Fatal(err)
	}
	if result.Outcome != model.FitOutcomeFitted {
		log.Fatalf("catalogue answered %s", result.Outcome)
	}
	for i, e := range result.Entries {
		pick := result.Pick != nil && *result.Pick == int64(i)
		fmt.Printf("%-40s fit=%s ready=%t download=%d pick=%t\n",
			e.Title, e.Fit, e.Availability == model.AvailabilityServed, e.DownloadBytes, pick)
	}
}
```

`result.Outcome` is `fitted` with the catalogue version, `result.PoolBytes` and
every entry, or `invalid`, `unavailable` or `forbidden` with no entries.
Choosing an entry, downloading it and selecting it are separate operations. An
application asks OA's setup step for them through
`abstraction.facade/applications@3` `RequestSetup`, and the person answers the
step's own question ([CONTRACT.md](CONTRACT.md#the-catalogue)).

## Is that the same model as this one?

```
$ modelget identify Qwen3.6-35B-A3B-MTP-GGUF qwen/qwen3.6-35b-a3b
qwen3.6-35b-a3b   Qwen3.6-35B-A3B-MTP-GGUF
qwen3.6-35b-a3b   qwen/qwen3.6-35b-a3b

same model. one of these can answer for both.
```

`identity` answers that question. It lives in its own module,
`github.com/openabstractions/abstraction-model/identity`, with no imports
outside the standard library, so a router or a storage inventory source can
take it without the download stack. `abstraction-router`,
`abstraction-storage-over-local-stores` and `abstraction-inference` import it.

```go
identity.Family("unsloth/Qwen3.6-35B-A3B-GGUF:Qwen3.6-35B-A3B-UD-Q4_K_XL.gguf")
// "qwen3.6-35b-a3b"
identity.Same("Qwen3.6-35B-A3B-MTP-GGUF", "qwen/qwen3.6-35b-a3b")  // true
```

**Every token that is not known packaging is kept.** Stripping a list of
noise words would collapse `gemma-4-26b-a4b-it-ultra-uncensored-heretic` onto
`Gemma-4-26B-A4B-it`, and a request for Google's release would be answered by
an abliterated fine-tune. Over-splitting costs a missed saving; over-merging
answers with the wrong model.

**Quantisation is a separate axis.** The same weights at `Q4_K_M` and at
`UD-Q4_K_XL` are one model for routing and two files for storage: one
`Family`, two `Quant`s.

The 42 identifiers in [`testdata/identifiers.tsv`](testdata/identifiers.tsv)
were read from four running services, and Go and Python are held to them
byte-for-byte. The Python package is in [`python/`](python/README.md) for
ComfyUI nodes.

**Known limit of the naming rules.** A speculative-decoding draft head
shipped as its own file (`mtp-gemma-4-26B-A4B-it.gguf`) lands in its
parent's family, because `mtp` has to be dropped for
`Qwen3.6-35B-A3B-MTP-GGUF` to meet `qwen/qwen3.6-35b-a3b` and this parser
does not care where in a name a token sits. `mmproj` and `vae` are handled,
as roles that never become the base.

What a machine already holds belongs to the storage inventory,
`abstraction.storage/inventory@1`. `abstraction-storage-over-local-stores` is
one source: it publishes an `abstraction.model/descriptor@1` manifest for each
model it can name.

## What resolution guarantees

**The digest is published by the registry.** HuggingFace publishes
`lfs.sha256`; Ollama names its blobs by digest. This layer obtains that
number before a byte moves, so the layer below has something to refuse
against. When a registry will not say, this refuses:

```
hf: model.gguf in org/repo@main has no lfs.sha256
    — refusing to fetch bytes nobody can check
```

**A model reference selects one file.** `hf://org/repo@revision#quant`
selects one file from a repo that may hold twenty quantisations, and refuses
to guess between them. It pins to the resolved commit, so a job that resumes
next week fetches the bytes it started on.

**A local copy is found by a stat.** Ollama (`blobs/sha256-<hex>`) and the
HuggingFace cache (`blobs/<etag>`, the sha256 for LFS) name files by content,
and Lemonade reads the HuggingFace layout. Once a registry has told us the
digest, a local hit becomes a `file:` source at priority 0, and
`download.Runner` tries it first. LM Studio names files by filename only and
cannot be matched. The layer below verifies whatever it copies, because a
store's filename can claim a hash its bytes no longer have.

## Use it

```bash
modelget get hf://bartowski/Qwen2.5-0.5B-Instruct-GGUF#IQ2_M -o D:/models/
modelget list                     # what is in flight, and what finished
modelget resume                   # pick up everything interrupted
modelget where <ref>              # digest, size, and where it can be had
```

A download killed with `SIGKILL` partway through resumes, in a separate
invocation, from the byte the dead process had proven, and delivers a file
whose sha256 matches what HuggingFace published
([transcript](https://github.com/openabstractions/abstractions/blob/main/docs/results/RESUME1.txt)).
Checkpoints happen on bytes or elapsed time.

## Limits

- **Immediately after a crash, `resume` waits** until the dead owner's lease
  lapses, and says so with a countdown.
- **Multi-file artifacts are not supported.** Sharded safetensors, diffusers
  directories and ONNX-with-external-data are one artifact in several
  files, and a Spec describes one file with one digest.
- **Credentials are referenced.** The record holds `"credential": "hf"`; the
  secret comes from `$ABSTRACTION_CRED_HF` at the moment of the request
  (`HF_TOKEN` is accepted as an alias). Anything resuming a job needs the
  credential in its own environment.
- **Only `.gguf` is auto-selected.** Name a file explicitly for anything
  else.

## Tested

```bash
cd go && go test ./...
```

`model.thrift` includes `../abstraction-download/request.thrift`.
Regeneration needs sibling `abstraction-model` and `abstraction-download`
checkouts at matching revisions: generate the download request with
`--named-codecs`, and generate model with
`--go-import=request=github.com/openabstractions/abstraction-download/go/abstraction/download/request`.
Installed generated API consumers use the normal package dependency on
download request.

Python carries two packages: `abstraction-model` (`python/`, the identity
rules a ComfyUI node uses) and `abstraction-model-protocol` (`py/`, the
generated client). Both carry the release's one version from 0.8.0.

<!-- BEGIN GENERATED PERMISSION DEFINITIONS -->

## Permission definitions

Generated from the existing compiled catalogue. [RIGHTS.json](RIGHTS.json) contains the complete action/profile records, disclosure, lifecycle, first-use behavior, selector support and finite bundles.

This reference records compiled receiving support; RIGHTS.json names the compilation context. A connected runtime advertises current availability and selector support. These definitions supply no grant.

| Action | Resource profile | Owning operations | First-use targets | Compiled receiver |
|---|---|---|---|---|
| `abstraction.model/lookup` | `abstraction.rights/legacy-exact-string@1` | `abstraction.model/resolver@1#Resolve` | Legacy `exact` | served in compiled context |

<!-- END GENERATED PERMISSION DEFINITIONS -->
