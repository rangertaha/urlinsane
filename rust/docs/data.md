# Data: sources and storage

urlinsane-rs learns from data, so the data layer is the foundation. This document covers the two
collection layers — **L0 Teacher** (the Go teacher) and **L0b Observed** (mined human typos) — and
the **L1 storage** layer that holds everything the models train on and serve from.

Nothing here changes the Go project beyond adding one additive subcommand: the `urlinsane` Go CLI,
its output, its hashes and its stores do not change. Go appears only as the L0 teacher.

![Data sources and the learning loop](diagrams/data-and-loop.svg)

## L0 — Teacher (Go)

The Go version is the **teacher**: its rule-based algorithms generate labelled training data for the
Rust networks, and nothing else about Go is carried over.

A new, **additive** `datasets corpus` subcommand lives in the Go tree (`cmd/datasets/`). It calls the
Go variant generators directly — no scan engine, no network, no store — and writes JSON-lines files
to:

```
rust/corpus/<algo>/<lang-or-layout>/<class>.jsonl
```

Each line is one generated variant:

```json
{"class": "...", "algorithm": "...", "language": "...", "keyboard": "...",
 "input": "...", "variant": "...", "distance": 0}
```

- **Inputs** are the clean lists under `datasets/` (domains, entity names, package names, sources),
  split **train / val / test** with a **fixed seed** so the split is reproducible.
- A **manifest** records the Go commit, each algorithm's version, and a hash of the dataset the
  export was built from — so any corpus traces back to exact teacher code and inputs.
- `rust/corpus/` is **git-ignored**: it is a build artifact of the teacher, regenerated, not
  committed.

Because the subcommand only reads `datasets/` and writes under `rust/corpus/`, the Go CLI, its
output format, its hashes and its stores are left untouched.

## L0b — Observed (mined human typos)

Rule-generated data captures what the algorithms know; real people make mistakes the rules miss. A
`mine` tool extracts empirical **typo → correction** pairs from **public** corpora only:

- Wikipedia / Wiktionary revision fixes (edits that correct a spelling),
- GitHub typo-fix commits,
- open spelling-correction sets such as the **GitHub Typo Corpus** and **Birkbeck**.

Each pair is labelled with its language and, where derivable, its keyboard layout, and tagged
`source = observed` so observed data can be weighted separately and held out for evaluation. Output
matches L0's JSON-lines format, so both collection layers ingest the same way.

**Keystroke data** (timing, backspaces, near-miss keys) is a later, **gated** input used **only**
from consented or public research datasets — never captured without consent. It refines the keyboard
model when available but is not required.

## L1 — Storage (SurrealDB)

Storage is **SurrealDB 3.x** (the current major; "4+" was requested but is not yet released),
embedded via the **`kv-surrealkv`** feature for the embedded SurrealKV engine. (The SDK needs Rust
≥ 1.89.) It runs embedded by default, can target a remote server so workers and agents share one
store, and runs in-memory for tests.

### Schema — tables and relations

- **`name`** (text, class, language, parts, source, embedding) and **`package`** (registry, name,
  popularity, first-published, maintainers, risk flags; protected = top-N per registry + allowlist).
- **`name ->variant_of-> name`** — the variant graph (algorithm, language, keyboard, distance, score,
  model, source ∈ {teacher, observed, real, agent, generated}).
- Per-language **`homophone`** / **`homoglyph`** / **`synonym`** / **`numeral`** relations, and
  keyboard **`layout`** geometry.
- **`history`** — ordered variant sequences, for the temporal model.
- Model-lifecycle tables: **`model`** cards, **`training_job`**, **`evaluation`**, **`promotion`**;
  and **`feedback`** linked to the variant it judges (agent, session, time).
- **`scan ->has-> dependency ->flagged_as-> finding`** — a scan, its dependencies, and the findings
  raised against them (target, score, structured evidence, severity, triage).
- **`variant ->checked_by-> lookup`** — online checks (later).
- **`signal`** — links a collected item to the model decision that prompted its collection (audit of
  the active-learning loop).
- An **HNSW / cosine vector index** on `name.embedding`, powering retrieval and `similar`.

### Ingest

Three idempotent paths, all keyed by `(class, algorithm, lang-or-layout, input, variant)` so re-runs
never duplicate:

- **`db seed`** — load the `datasets/` reference data.
- **`db sync <registry>`** — pull popular names and metadata from a registry.
- **`db import <corpus>`** — ingest an L0 / L0b JSON-lines corpus.

The schema lives in **`store/schema.surql`** (SCHEMAFULL, indexed on text / class / language), applied
by **versioned startup migrations**; saved queries live in `store/queries/*.surql`.

### A training set is a query

There is no separate "dataset file" to drift out of sync with the store. **A training set is a
query** against L1, and a **model card stores that query plus the hash of the data the query
returned** — so every model traces to the exact rows it learned from.

## See also

- [orchestration.md](orchestration.md) — collectors, scheduler, job queue, and the lifecycle
  pipeline that drives this loop.
- [networks.md](networks.md) — the L2 models that train on this data.
- [detection.md](detection.md) — how the stored variants and embeddings serve detection.
