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
rust/corpus/<algo>/<key>/<class>.jsonl
```

`<key>` is a layout, a language, `_multi` or `_any` (see
[algorithms/](algorithms/README.md#corpus-paths)).

Each line is one generated variant:

```json
{"class": "...", "algorithm": "...", "language": "...", "keyboard": "...",
 "input": "...", "variant": "...", "distance": 0, "scope": "label"}
```

- **Inputs** are the clean lists under `datasets/` (domains, entity names, package names, sources),
  split **train / val / test** with a **fixed seed** so the split is reproducible.
- A **manifest** records the Go commit, each algorithm's version, the public suffix list version the
  teacher compiled in, and a hash of the dataset the
  export was built from — so any corpus traces back to exact teacher code and inputs.
- `rust/corpus/` is **git-ignored**: it is a build artifact of the teacher, regenerated, not
  committed.

- **`--whole-host` mode.** By default the teacher varies only the registrable label of a domain
  (`"scope": "label"`). The additive `--whole-host` mode varies the full host, subdomain labels
  included (`"scope": "host"`), so cases like `wwwexample.com` and `login-example.com` have
  teacher data.
- **New source files**, added under `datasets/` and shared by Go and Rust, each licence-checked
  first:
  - a language- and IPA-tagged sibling of `phonetics/homophone`, written by the same
    `scripts/crosshomophones.py` run; the existing file is unchanged;
  - `languages/<lang>/ordinal.lst`: ordinal words and suffixes (Wiktionary, CLDR);
  - `languages/<lang>/inflection.lst`: singular/plural pairs (UniMorph, Wiktionary).

Because the subcommand only reads `datasets/` and writes under `rust/corpus/`, the Go CLI, its
output format, its hashes and its stores are left untouched.

## L0b — Observed (mined human typos)

Rule-generated data captures what the algorithms know; real people make mistakes the rules miss. A
`mine` tool extracts empirical **typo → correction** pairs from **public** corpora only:

- Wikipedia / Wiktionary revision fixes (edits that correct a spelling),
- GitHub typo-fix commits,
- open spelling-correction sets such as the **GitHub Typo Corpus**.

**Birkbeck** (a public spelling-error corpus) is mined too, but it is **held out whole for
evaluation** across all models and never used in training, so correction accuracy is measured on
data no model has seen.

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
  popularity, first-published, maintainers, risk flags), which is the lexicon's `PACKAGE` role plus
  its facts; which names are protected is the scenario's `lex ->protects-> lex` set.
- **`name ->variant_of-> name`** — the variant graph (algorithm, language, keyboard, distance, score,
  model, source ∈ {teacher, observed, real, agent, generated}).
- Per-language **`homophone`** / **`homoglyph`** / **`synonym`** / **`numeral`** relations, and
  keyboard **`layout`** geometry.
- **`token`**, **`phrase`** and the relations **`part_of`**, **`attaches_to`**, **`modifies`**,
  **`compound`**: each name's **name tree** as a graph, so analysis can query structure (for
  example, every package whose `CORE` is `dateutil` with an affix attached).
- **`edit`** on each `variant_of` edge: the edit script (level, op, node, kind) that turns one tree
  into the other.
- **`lex`**, **`lex_fact`** and the per-class **`lex_view`** queries, with the relations `protects`,
  `part_of` and `has_token`: the **lexicon**, a database of known tokens per role (subdomains,
  suffixes, domains, every valid package name, affixes, keywords, words, person names) with
  per-entry facts. Tries, the protected set, gazetteer features and existence checks are built from
  it. See [lexicon.md](lexicon.md).
- **`grammar`**, **`role`**, **`label_rule`**, **`parse_example`**: the data that defines the
  tokenizer per class (split grammars, the role catalogue with its constraints, weak-label rules,
  annotated parses), plus **`proposal`** and **`review_item`** for human input awaiting review. See [tokenizer.md](tokenizer.md#extending-the-tokenizer-with-data-and-human-input).
- **`history`** — ordered variant sequences (as edit scripts), for the temporal model.
- Model-lifecycle tables: **`model`** cards, **`training_job`**, **`evaluation`**, **`promotion`**;
  the orchestration **`job`** queue ([orchestration.md](orchestration.md)); and **`feedback`** linked
  to the variant or finding it judges (agent, session, time).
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
returned** — so every model traces to the exact rows it learned from. Every training query excludes
the test split and the gold-set names, so neither leaks into training.

## See also

- [orchestration.md](orchestration.md) — collectors, scheduler, job queue, and the lifecycle
  pipeline that drives this loop.
- [networks.md](networks.md) — the L2 models that train on this data.
- [detection.md](detection.md) — how the stored variants and embeddings serve detection.
