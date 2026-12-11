# The networks and how they work

This is the L2 layer of urlinsane-rs: the neural models that learn variants of named
strings, and the L3/L4 structure that instances them per algorithm, language and class.
L2 knows nothing of typos, classes or languages — it is architectures and a training
loop. The meaning is layered on above it.

![Model types](diagrams/networks.svg)

## The five architectures

### Confusability encoder (the backbone)

A contrastive encoder that maps a name to an embedding, trained on the variant graph so
that visually, phonetically or typo-confusable names land close together and unrelated
names land apart. It is the backbone of the system: the same embedding powers both
**retrieval** (approximate-nearest-neighbour search for the protected targets a candidate
might imitate) and **scoring** (a similarity signal inside detection). Its vectors are
written to L1 storage and indexed there (HNSW / cosine over `name.embedding`), so retrieval
is a store query rather than a re-inference. Shape: `chars → d-model → embedding`,
L2-normalised.

### Char seq2seq

A character-level transformer encoder-decoder. It takes an input string plus a `Context`
embedding and samples N candidate variants, each with a log-probability. This is the
generative workhorse for `generate` and for a class model's own proposals. Shape:
`string + Context → sampled variants + log-probs`.

### Edit-op tagger

A bidirectional char encoder with a per-position classifier that labels each position with
an edit operation — substitute, insert, delete, transpose or swap. It is fast and
explainable: the labels *are* the edit path, which feeds directly into structured evidence.
Shape: `chars → per-position edit labels`.

### Char LM

An autoregressive character language model that returns a length-normalised log-probability
— a plausibility score for a string. It does not generate; it ranks and dedupes the
candidates the other models produce, so implausible constructions fall away. Shape:
`string → plausibility score`.

### Sequence (temporal)

An autoregressive model over an ordered history of a name's variants that predicts the next
likely ones. It drives `predict` — for example package name-drift, so a likely next squat
can be pre-registered or pre-blocked. Shape: `ordered history → next variants`.

## Context conditioning

Every architecture takes an optional `Context` embedding, because a name is judged in
context, not in isolation — the same string can be innocent in one project and a squat in
another. `Context` carries:

- **ecosystem / registry** — npm, PyPI, crates, and the registry's own rules;
- **target embedding** — the protected name a candidate may be imitating;
- **co-occurring dependencies** — what else is declared alongside it;
- **language / script** — the writing system and language in play;
- **requested kind** — on the generate path, the edit kind to produce (for example
  `misspelling.vowel`), so one network can serve several kinds. See
  [algorithms/](algorithms/README.md).

Context conditions the encoder, the seq2seq encoder and decoder, the tagger, the char LM
and the sequence model alike. It is an input, never a hard switch.

## Instancing: per language, per layout, per class

A single architecture becomes many concrete networks. Two axes do the instancing.

![Model composition](diagrams/model-composition.svg)

### L3 — one network per algorithm skill, keyed by language or layout

Each L3 algorithm exposes one trait,
`Algorithm::propose(span, &Context) -> Vec<Rewrite>`, backed by its own networks:

- **keyboard** — one network per layout; a new layout is just data (geometry), not code.
- **phonetic** — one model per language (grapheme ↔ phoneme); cross-language homophones by
  chaining two languages.
- **misspelling** — one model per language.
- **visual (homoglyph)** — lookalikes across scripts, per-script where it matters.

`(algo, lang | layout)` **resolves** to that language's or layout's network, or to the
shared **`_multi`** fallback when no specific one exists — so coverage degrades gracefully
rather than failing. Weights live at `models/algo/<name>/<lang-or-layout>` (for example
`models/algo/phonetic/de`, `models/algo/keyboard/azerty`, `models/algo/phonetic/_multi`).

### L4 — one set of networks per string class

Each class (`Package`, `Repository`, `ContainerImage`, `CiAction`, `Domain`, `Username`,
`Email`, … `Entity`) owns its own seq2seq / edit-op / char-LM instances from L2, trained on
its slice of the variant graph. A class model **composes** the L3 algorithm proposals with
its own generation and applies per-registry structure (npm scopes, PyPI PEP 503, Go module
paths, Maven `group:artifact`), then the candidates are merged, deduped and ranked by the
char LM. Weights live at `models/class/<class>/<arch>`.

A class also carries a few small heads that are instances of the five architectures, not new
ones. The [algorithm pages](algorithms/README.md#class-heads) define them: `segmenter` and
`permuter` (token structure), `ranker` (hybrid kinds), `affix_lm` (affix vocabulary) and the kind
head.

## The intent classifier head

Each class model carries an **intent classifier** head that scores
`P(intentional | variant, target, context)` — the main lever against false positives. It
separates an accidental human slip (fat-finger, misspelling, mis-hearing — clustered at
keyboard or phonetic distance 1) from an intentional construction (homoglyph, combosquat,
a `-js` / `-cli` affix, a semantic swap). It is trained with mined accidental pairs as
negatives and adversarial / known-squat pairs as positives. Each L3 algorithm also declares
an intent **prior** (accidental- or intentional-leaning edits); the learned head can
override that prior from context.

## Backends and the ModelStore

Training and inference run on **`burn` 0.22.x**. On CPU the backend is **`burn-flex`** (or a
CubeCL CPU backend); accelerated backends go through **CubeCL (wgpu / cuda)**, with Fusion
on by default. A GPU is optional — the default supply-chain build targets batched,
multithreaded CPU inference. The training loop and metrics are generic over the architecture,
behind the `train` feature.

Weights are served by a **`ModelStore`**:

- **embedded defaults** compiled in with `include_bytes!` from `rust/models/`, so a build
  ships ready to run with no download;
- **disk / DB overrides** layered on top, so a promoted bundle or a local experiment can
  replace a default without a rebuild.

Every weight file carries a **`ModelId = (layer, name, lang-or-layout?, class?, version)`**
plus the **hash of the data it was trained on**, so a served model traces back to exact
inputs. A model card stores the training-set query and that data hash together; `promote`
publishes a new immutable version.

## See also

- [algorithms/](algorithms/README.md) — one page per teacher algorithm: which network learns it, forward and inverse.
- [kernel.md](kernel.md) — how a request compiles to a hybrid ANN+DAG plan that invokes these networks.
- [architecture.md](architecture.md) — the layer model and crate layout these networks sit in.
- [data.md](data.md) — the corpora and SurrealDB store the networks learn from and write to.
