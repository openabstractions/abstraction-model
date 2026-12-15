# abstraction.model contract

Remote profile: the current service methods retain `local` (explicit or
default); the general paired listener does not offer this capability. Retained
capability-specific delegation keeps its existing contract and is separate
from that listener. Held by: `idl/gen/service_test.go`
(`TestDispatcherTableCarriesRemoteProfile`) and `serve/runtime_remote_test.go`
(`TestRemoteRuntimeDescribeUsesLiveGrantAndExplicitServices`).

[`model.thrift`](model.thrift) defines `abstraction.model/resolver@1`,
same-account identity-bound model lookup through explicitly configured
registry providers, and `abstraction.model/manifest@1`, the same lookup
published as a storage descriptor, and `abstraction.model/catalog@1`, the
release-curated model catalogue ranked for one use on this machine. The
runtime serves `resolver@1` and `catalog@1` on one endpoint (`go/service`); no
server registers `manifest@1` (see "Not built"). This file states the obligations a
provider meets; [README.md](README.md) holds the walkthrough.

Binds: `model.thrift`

## Reading this page

The conventions every OA contract carries are stated once in [CONVENTIONS.md](https://github.com/openabstractions/abstractions/blob/main/idl/CONVENTIONS.md); a rule here that applies one cites its `CONV-` id.

Key words follow idl/CONVENTIONS.md.

The rule ids below, such as `MODEL-C1`, are what tests and refusals cite. A
retired id is never reused; [HISTORY.md](HISTORY.md) keeps it with the
release it left.

| Letter | Meaning |
| --- | --- |
| C | resolution and descriptor rules |
| K | the model catalogue and its fit rule |

## Resolution

`ModelResolver.Resolve` accepts a [model reference (`Ref`)](https://openabstractions.github.io/reference.html#concept-model.ref)
and uses providers configured by the service host.
The service accepts no provider configuration, local backing-file path or
download destination from a caller. `Ref.File` identifies a file inside a
model repository; it does not grant a local filesystem path. The service
performs lookup only and submits no work.

`LookupResult.request` is present exactly when `outcome` is `resolved`. The
request preserves the complete artifact identity, size and ordered source
list. Its nonempty digest must be SHA-256 with 32 hexadecimal bytes; size
zero remains unknown and negative size refuses. Sources must satisfy the
portable HTTP(S) request validator.

A source carrying attributes, headers or nonzero priority refuses as
unsupported, except the credential name of the Ref itself. A local/file
source, private Sink or existing handoff Request identity also refuses. A
service never silently removes such a source because another source is
portable. Explicit native adapters retain those uses. HTTP URL user
information refuses through the existing execution validator.

**[MODEL-C1] Credential application.** The service MUST apply a `Ref`'s
named credential to its registry metadata requests, through
[`abstraction.credentials/applier@1`](https://openabstractions.github.io/reference.html#concept-credentials.applier-service) with consumer
`abstraction.model/resolver@1` and the [Program](https://openabstractions.github.io/reference.html#concept-identity.listener-program-need)-proven caller as subject.
Every source of the resolved request MUST carry the same `credential` name.
Every source MUST NOT carry a header or a secret. The service MUST read an
applier refusal of `unknown`, `expired`, `revoked`, `lost`, `not_permitted`,
`target_refused`, `consumer_refused`, `unsupported_kind`, `invalid` or
`forbidden` as `unsupported_mapping`. The service MUST read an applier that
cannot answer as `unavailable`. A host configured without an applier MUST
refuse such a `Ref` as `unsupported_mapping` before any registry request. A
redirect to another host MUST NOT carry the applied headers.

The six [Ref](https://openabstractions.github.io/reference.html#concept-model.ref) fields are passed directly to the selected resolver. HF lookup
rejects simultaneous File and Quant and revision path/query delimiters;
Ollama rejects File and Quant because that resolver does not use them.
Custom registry providers receive every field without a string round trip.

`model.NewServiceRegistry(providers...)`, which backs `ModelResolver`,
performs no local-store discovery. `service.Listen(endpoint, registry)`
requires a nonnil configured registry. Configure Add/SetLocal before serving
concurrent calls. Selecting a native registry with local augmentation
explicitly can yield unsupported mappings. Providers must honor their
context; provider configuration and implementation are trusted service-side
code.

The receiver obtains shared `listen.Program` evidence and rechecks the peer
user against the host account before invoking a provider. Caller-supplied
fields do not supply identity. Native process/path proof remains unavailable
on macOS; this service does not weaken that requirement. Authenticating the
server to the caller remains the shared transport's separate obligation.

## The descriptor is the model identity

**[MODEL-C2] The descriptor's keys.** A manifest of kind
`abstraction.model/descriptor@1` MUST carry a descriptor whose keys are
`family`, `quant`, `format`, `architecture`, `size_label`, `finetune`,
`base`, `source`, `role` and `context_length`. [`family`](https://openabstractions.github.io/reference.html#concept-model.family-identity) is what two names from two programs
must agree on for one model to answer for both. `quant` MUST be spelled as
this layer's identity rules spell it, in lower case. `context_length` is
the context the weights were trained for, in tokens, as a decimal integer,
read from the weights' own header (GGUF's
`<general.architecture>.context_length`). Every key is optional;
an absent key states that the publisher could not say it. A publisher MUST
NOT write a key it did not read.

**[MODEL-C3] [Component](https://openabstractions.github.io/reference.html#concept-model-identity.component) roles.** A component is part of a family. `role`
MUST name it: `weights` for the servable artifact a family is built from, or
a storage inventory source's own closed vocabulary for a part beside it —
`projector` and `vae` are the seeded values, read from the same classifier
that names an entry's `role` (`abstraction.storage/object@1`'s roles).
`text_encoder`, `audio_vae` and `upscaler` are also component roles: the
parts a picture or video model set lists beside its `weights`. A
descriptor with no `role` key states `weights`; the key exists so a reader
does not have to reclassify the file itself. `base` carries a second meaning
for a component: the family it belongs to, read from the component's own
name when that name derives one (`mmproj-<family>`, `<family>-vae`), beside
`base`'s other meaning, the model a weights file was fine-tuned from. A
router that folds a component's identity into its base family's detail MUST
read `base` for the target and `role` for the word it lists the component
under. A component whose `base` cannot be derived keeps its own `family`,
listed under it and distinguished by `role`.

That descriptor is the identity of the weights, wherever they are named:
`ModelManifest.Resolve` publishes one for a registry reference, and a
storage inventory source publishes one for a file a store holds. A reader
that has a descriptor for a name uses the `family` it declares. A reader
with no descriptor for a name may fall back to parsing that name by this
layer's identity rules, and says which of the two it did.

## The catalogue

`catalog@1` answers which model a person or application should use for one
use (`chat`, `code`, `vision`, `embed`, `image`, `video`) on this machine,
from the offers of the installed packages (research/first-run/DECISION.md §3
and §4).
Prose says catalogue; identifiers say `catalog`.

**[MODEL-K1] A versioned document.** The runtime composes the catalogue from
installed packages' offers: for `chat` and `code`, the chat offers of the
installed package whose `default_for` names chat, in its `models.json` order.
An offer whose `base_model` names another offer of the package stays out of
the ranking. Its version is `<package>@<version>`. Before that package is
installed, the engine catalogue's copy of its offers stands in.

**[MODEL-K2] Fit.** `Fit(use)` MUST answer every entry the catalogue lists for
the use, strongest first, each with its fit word, the numbers it used and its
availability. The need is the entry's size plus its KV cache at the use's
context plus its startup residual plus 1 GiB. The size is the offer's files
together, the KV cache is `resources.kv_bytes_per_token` times the use's
context times `resources.conversation_slots`, and the startup residual is
`resources.base`. The residual is a curated upper bound for the pinned engine
at the use's context and its slot count. It includes recurrent state with its
MTP copies, compute and output buffers, non-KV draft context and the
provider's cache allowance. It excludes weights, the main and draft KV
already counted by the KV term, and the separate 1 GiB margin. An absent
number contributes zero, and an absent slot count reads as one, with no
production fit measurement. A changed engine or
profile needs a newly curated residual. The pool is what a new `card:0`
lease could take now without a yield: the lease book's free amount (RES-L2),
net of measured use and the unoccupied part of every live lease. A card
carved from memory, or one the instrument cannot read, takes the machine's
memory pool. The engine's atomic acquire decides at load time.
An entry fits when its need is within the pool and is `no` otherwise. An
entry whose family `abstraction.router/router@1 Offer` reports served is
`served` with nothing to download, on this computer before a paired runtime;
a hosted (cloud) server never makes an entry served. Fit MUST NOT read a
weight file, ask a registry, submit a job or change anything. A use the
catalogue does not list is `invalid`; a pool or offer read that cannot answer
is `unavailable`. Fit is gated like router@1 Offer, by
`abstraction.router/inventory.read` on `abstraction.router/inventory`.
A fitted answer's `pick` is the index of the first entry in rank order that
this computer serves or that fits here, and `smallest` the index of the entry
this computer could run with the least need. An entry a paired runtime
serves is neither, and each is absent when there is none, and on every
outcome other than `fitted`.

**[MODEL-K4] A source is never a path.** An entry's source is a registry,
repository, revision and file, with the file's `sha256:` digest.

**[MODEL-K12] Context per use.** Each use has one context length; `code` and
`chat` are at least 32,768 tokens.

**[MODEL-K13] Representations of one file.** Rulings 2026-11-22 §2 (Store
and catalogue). An entry names one file by its decoded digest, and the
catalogue MAY list the forms of that file it vouches for in the optional
`representations`, at most four. Each carries its kind, `plain` or
`oa-archive`, its own bytes `digest` and `size`, and for an archive the
`entry` holding the file and the unit `encodings` it uses beside `stored`
(provider kit INF-MP6). A `plain` representation's digest and size MUST be
the entry's `digest` and the catalogue entry's file size; an archive's digest MUST differ from
it. The entry's `digest` stays the decoded file's: fit, router aliases and
rights see one model file, and the person sees one model. An absent list
says the file is plain. A reader MUST pass over a representation whose
kind it does not know, and the loader's `modelpack.ChooseRepresentation` is the rule:
an archive a source can serve, then the plain file. A package whose bytes
match a digest listed here is admitted as vouched (INF-MP13). On this
machine, OA's own catalogue of what it holds keeps the same words
(INF-MP16).

An entry whose licence requires an agreement is never listed (DR-16).
Choosing an entry, downloading it and selecting it are separate public
operations: Setup downloads through the job service and selects through
`abstraction.inference/selection-operator@2`.

**[MODEL-K14] Fit for whole-task recipes.** `catalog@1 FitRecipes` returns the
ranked recipes of the package that makes the use. A recipe names the model
set and engine the Router offers as one whole task. The recipe sources hold
the ranked names. The recipe owner supplies the member digests and sizes,
measured peak and measured presets. Fit compares the peak to this machine's
free pool and reads Router Offer for `availability`. A served recipe's fit
still describes this machine. A measured time is returned only for the
exact requested width, height and frame count, with all three positive.

The account's Storage inventory establishes whether every member digest is
present as an object in some store or the download archive. The reply
exposes only the recipe's completeness. It includes no digest, store or
path. Complete recipes have zero download bytes. Incomplete recipes carry
the entire pinned set's size. Fit reads no weight files and starts no work.
The existing Router inventory read grant covers the coarse completeness
bit. Storage and Download keep their own contracts and rights checks.

The pick is the first complete recipe that fits, then the first complete
recipe that is slow, then the first recipe that fits. Absent those choices
there is no pick. A stock workflow enters the ranking only as a declared
recipe with the same evidence. The authored template defaults to the OA
recipe when there is a pick and keeps its stock default otherwise.

**[MODEL-K15] A launch's need from an offer.** A launch's need is the offer's
`resources.peak` where stated. Otherwise, and for a launch with a chosen
context, it is the files' size plus `kv_bytes_per_token` times the context
times `conversation_slots`, plus `base`. The memory check that hides a
Download row and Setup's video question read this need. An offer with
`terms` gets no Download row; only a flow that asks the person to accept
those terms sets it up.

## A caller inside a box

A caller inside an OA box (identity ID-O1) never makes the service read a
local file: `Resolve` answers `forbidden` to a boxed caller for a registry
whose resolver reads local files (`Registry.ReadsLocalFiles`; Ollama's store),
and resolves every other registry as for any caller (box admission ruling of
2026-11-23, §3). For every caller, an Ollama name or tag is plain path parts
below the store: a separator, a drive, a stream, a climb or a name ending in
a dot or space is refused before any file opens. Tests:
`TestBoxedCallerCannotSteerOllamaStoreRead`, `TestOllamaNamesStayInTheStore`.
## Outcomes

| Outcome | Meaning |
| --- | --- |
| resolved | A complete portable request is present. |
| invalid | The supplied reference is missing required identity or contains unsupported/ambiguous fields. |
| unavailable | No configured resolver could supply a mapping, or the lookup failed. This does not classify the failure as transient or permanent. |
| unsupported_mapping | The existing native mapping cannot be represented completely by the portable request. No partial projection is returned. |
| forbidden | Bound caller identity does not authorize this service account's lookup. |

## Bounds

The service owns no bytes and walks no directories. Stores, holders and what
a machine already holds are `abstraction.storage/inventory@1`'s, composed by
the runtime over its declared sources.

Go clients accept a fresh context per call and preserve default reuse. Calls
use a five-second default wait and a 1 MiB frame limit. The host bounds each
accepted connection to five seconds and admits at most 32 concurrent
connections. A caller waiting error is neither a permanent lookup refusal
nor authorization to submit, retry or cancel a job. A resolved request still
needs separate job admission and its own caller-owned identity and
requirements.

## Divergences

None declared for this release.

## Not built

- **The catalogue's refresh.** MODEL-K6's daily refresh as a cache job, the
  pick-time availability check of each source and the `slow` fit word's
  speed references (MODEL-K8). The gateway's read-only `oa_setup_fit` reads
  Fit for an assistant (mcp-gateway CONTRACT.md).

`Prepare(use, title)` (MODEL-K3) is not part of catalog@1. The setup step
owns preparation (the first-run design, §4): an app asks for it through
`abstraction.facade/applications@3 RequestSetup`, the gateway's
`oa_setup_prepare`, and the person answers the step's own question; the
step downloads, hosts and selects through its existing owners (architect
review 23, option (a), 2026-10-31).
- **`manifest@1` served.** The wire and generated clients exist; no server
  registers it, and `ModelManifest.Resolve` answers from no runtime.
- **A Python conformance record.** Python resolves `resolver@1` through the
  facade's `Machine().resolve_model_resolver`, which carries the shared facade
  transport; no Python model lookup run is recorded.
- **The remote form.** An application reaching this service on another
  machine's runtime has no binding. A resolved request is portable by
  construction, and no test composes a lookup on one runtime with a download
  on another. When it is built, a remote receiver MUST refuse every request
  that needs a person with the outcome `forbidden` ([Outcomes](#outcomes))
  and the reason "no person reachable on this runtime", until remote
  questions exist. A forwarded caller is the
  forwarding runtime's certificate subject; the agent behind it is an
  unverified label.

## Generated dependency packaging

Generate download/request.thrift with `--named-codecs`. Model generation
uses
`--go-import=request=github.com/openabstractions/abstraction-download/go/abstraction/download/request`;
these flags are recorded in generate.targets. Go module publication must pin
a download revision containing those exported codecs.

C++ consumers install the generated `abstraction_download_request` package,
then this repository's cpp package. `find_package(abstraction_model_api
CONFIG REQUIRED)` provides `abstraction::model_api`, which links
`abstraction::download_request`. No store, native download provider or C++
server is included.
