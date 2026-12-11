# Data: sources and storage

urlinsane-rs learns from data, so the data layer is the foundation. This document covers the two
collection layers — **L0 Teachers** (the Go teacher and the others) and **L0b Observed** (mined
human typos) — and the **L1 storage** layer that holds everything the models train on and serve
from.

Nothing here changes the Go project beyond adding one additive subcommand: the `urlinsane` Go CLI,
its output, its hashes and its stores do not change. Go appears only as the first L0 teacher.

![Data sources and the learning loop](diagrams/data-and-loop.svg)

## L0 — Teachers

L0 is every source of labelled correct ↔ incorrect **pairs** (the `Pair` type: correct, incorrect,
edit script, kind, channel, level, context, probability, teacher; [networks.md](networks.md#the-core-types)).
The Go teacher is the first and the seed, not the only one ([coverage.md](coverage.md#more-teachers)):

| Teacher | Gives |
|---|---|
| Go teacher | the 32 algorithms over `datasets/` (below) |
| other open tools | their algorithms' outputs, only where the licence allows; never copied as code |
| channel simulators | touch, swipe, voice, OCR, transliteration and Unicode-fold pairs, labelled by construction |
| real attacks | OSV `MAL-` advisories, registry takedowns, published research datasets |
| LLM harvesting | names many LLMs invent for synthetic task descriptions, checked for non-existence |
| people and agents | review answers, proposals and feedback, gated ([tokenizer.md](tokenizer.md#human-input)) |

Each teacher is a **collector** ([orchestration.md](orchestration.md)) with its own **manifest**
(code or model version, inputs hash, parameters) and a **licence record** (licence, source URL,
what use it allows). A teacher with no licence record does not run. **Every pair records its
teacher**, so training can weight teachers separately and evaluation can report each kind's
accuracy per teacher. All teachers write the same JSON-lines format, with a `teacher` field added.

### The Go teacher

The Go version is the **first teacher**: its rule-based algorithms generate labelled training data for the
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
  - a language- and IPA-tagged sibling of `phonetics/homophone.lst`, written by the same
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

- **`name`** (text, its confusable skeleton as a separate field, the exact structural keys, class,
  language, parts, source) and the **`package`** view (registry, name, popularity, first-published,
  maintainers, risk flags): the lexicon's `PACKAGE` entries plus their facts, not a separate table.
  Which names are protected is the scenario's `scenario ->protects-> lex` set.
- **`scenario`** — the scenario definition ([scenarios.md](scenarios.md)): classes, data sources,
  context features, task, policy, gold set and capabilities, versioned. `scenario ->protects-> lex`
  links it to its protected entries; its internal names and private registries live in its
  scenario-scoped lexicon layer ([lexicon.md](lexicon.md#provenance-and-safety)).
- **`registry`** — one row per registry or platform (`npm`, `pypi`, `crates`, `github`, a private
  registry, …) with its naming facts: the canonicalisation and **identity key** rule (PEP 503 for
  PyPI, `-`/`_` and case folded for crates.io), charset, allowed separators, case folding, length
  limits, and its "too similar" policy where it publishes one. Canonicalisation, the identity
  filter and the structure kinds read it.
- **`name ->variant_of-> name`** — the variant graph (algorithm, language, keyboard, distance, score,
  model, source ∈ {teacher, observed, real, agent, generated}, teacher).
- **`kind`** — the kind catalogue ([coverage.md](coverage.md#the-kind-catalogue)): one row per
  kind with `channel`, `level` (leaf, structure, identity, generative), `op`, `roles_read`,
  `roles_written`, `intent_prior`, `expert`, `constraint_query`, `identity_field`, `confirm_query`
  (the lexicon-fact predicate an identity kind is confirmed by), `classes`,
  `teachers` and `status` (`experimental`, `active`, `retired`). Versioned like the lexicon. The
  editor's kind vocabulary is the set of active and experimental rows; experimental kinds are masked
  out at serving, and ids are never reused. Each `variant_of` edge names its kind.
- **`teacher`** — one row per teacher: name, type (rule, tool, simulator, observed, real, LLM,
  human), manifest, licence record, the kinds and classes it covers, and its training weight.
- **`entity`** — the **entity record** that identity-level kinds edit: `{ name (tree), class,
  registry, namespace, owner, version_or_ref, links (repository, homepage), maintainers, created,
  signals }`. One row per resolved dependency or watched name; the name tree stays its core. For
  the `Shortcut@<program>/<os>` class the tree is the chord, and the entity adds `program`,
  `program_version`, `os`, `layout` and the `action` the chord triggers in that keymap
  ([keyboard.md](keyboard.md#shortcuts-chord-typos-and-suggestions)).
- **`coverage`** — the coverage matrix, one row per cell `(class, kind, resource)`, with `resource`
  null for kinds that use none: teacher pairs, observed pairs, real attacks, gold cases; typo
  hit-rate@N, correction top-1 and detect recall (with false positives on hard negatives), each per
  evaluation source; a `covered` or `synthetic-only` flag; for identity cells, the `unknown` rate;
  whether the Go teacher covers it; and when it was last evaluated. Written by `evaluate`, read by
  `analyze coverage` and the collection scheduler.
- Per-language **`homophone`** / **`homoglyph`** / **`synonym`** / **`numeral`** / **`grapheme`** /
  **`vowel`** / **`inflection`** relations, and keyboard **`layout`** geometry: the key table, now
  one row per `(key, layer)` output (position, row, column, finger, hand, layer, whether it is a
  dead key and what it composes) ([keyboard.md](keyboard.md)).
- **`keyboard_prior`** — slip weights learned from known typos, one record per layout and per
  layout family: substitution rates by key and layer, layer-miss rates per modifier, insertion and
  double rates, and dead-key outcome rates; the source counts behind them; and a version. Stored
  with the keyboard expert's model card and refreshed by the learning loop
  ([keyboard.md](keyboard.md#weighting-slips-from-known-typos)).
- **`pattern`** — the **pattern library**: a ranked correct → incorrect fragment at any level
  (`char`, `keystroke`, `chord`, `token`, `structure`, `identity`), with its scope (class, registry,
  language, layout or layout family, OS and program), the kind and channel, observed counts, rank, a
  `status` that follows the kind's (`experimental`, `active`, `retired`),
  the teachers that back it, and a version. Keystroke patterns
  ([keyboard.md](keyboard.md#keystroke-sequences-and-incorrectcorrect-patterns)) and chord patterns
  are its keystroke and chord levels. Patterns are mined from aligned pairs in the learning loop
  ([orchestration.md](orchestration.md#the-lifecycle-pipeline)), explain typos in findings, and
  drive the `keystrokes`, `shortcuts` and `patterns` tools. Mining reads only what a training query
  may read: public pairs, and the public target and kind of a confirmed finding; never test-split,
  Birkbeck or `gold_case` pairs, and never private names (internal names, private registries, a
  user's own keymap) ([decisions](decisions.md) #35). A pattern whose kind is `experimental` is masked like the kind,
  and each bundle freezes its pattern snapshot ([decisions](decisions.md) #37).
- **`keymap`** — one program's shortcuts: program, OS and program version, with **no layout**;
  per binding the chord → action, and whether it binds by **character** or by **key position**.
  The layout enters at query time, where it decides which physical key a character-bound chord
  lands on. Each binding also has a `destructive` flag that only records the source's own label (whether a finding
  treats the action as destructive is scenario policy, [decisions](decisions.md) #10), and a
  `source` of `default` (public keybinding files, published shortcut lists) or `user` (a user's
  own keybindings). `user` keymaps are private scenario data, held in the scenario-scoped layer
  like other private names ([decisions](decisions.md) #35). Keymap views in the lexicon are built
  from these records ([lexicon.md](lexicon.md#keymap-views-for-shortcuts)).
- **`token`**, **`phrase`** and the relations **`part_of`**, **`attaches_to`**, **`modifies`**,
  **`compound`**: each name's **name tree** as a graph, so analysis can query structure (for
  example, every package whose `CORE` is `dateutil` with an affix attached).
- **`edit`** on each `variant_of` edge: the edit script (level, op, node, kind) that turns one tree
  into the other.
- **`lex`**, **`lex_fact`** and the per-class **`lex_view`** queries, with the relations `protects`,
  `part_of` and `has_token`: the **lexicon**, a database of known tokens per role (subdomains,
  suffixes, domains, every valid package name, affixes, keywords, words, person names) with
  per-entry facts. Tries, the protected set, gazetteer features and existence checks are built from
  it. The facts include those the identity kinds read: **registry presence** per name (which
  registries hold it, public or private, first seen on each), **ownership and rename history**,
  **ref history** (tags, where they pointed and when they moved), **link facts** (a package's
  repository and homepage, and whether the repository links back) and **domain expiry** for
  namespace and maintainer domains. See [lexicon.md](lexicon.md#facts-for-identity-kinds).
- **`grammar`**, **`role`**, **`label_rule`**, **`parse_example`**: the data that defines the
  tokenizer per class (split grammars, the role catalogue with its constraints, weak-label rules,
  annotated parses), plus **`proposal`** and **`review_item`** for human input awaiting review. See [tokenizer.md](tokenizer.md#extending-the-tokenizer-with-data-and-human-input).
- **`history`** — ordered variant sequences (as edit scripts), for the temporal model.
- **`gold_case`** — the frozen, per-scenario gold set: known-bad positives and hard negatives, each
  with its scenario, class, expected verdict, source and who signed it off. Gold-set candidates from
  review wait as `proposal` rows until signed off. Training queries exclude these names.
- Model-lifecycle tables: **`model`** cards, **`training_job`**, **`evaluation`**, **`promotion`**;
  the orchestration **`job`** queue ([orchestration.md](orchestration.md)); and **`feedback`** linked
  to the variant or finding it judges (agent, session, time).
- **`scan ->has-> dependency ->flagged_as-> finding`** — a scan, its dependencies, and the findings
  raised against them (target, score, structured evidence, severity, triage).
- **`variant ->checked_by-> lookup`** — online checks (later).
- **`signal`** — links a collected item to the model decision that prompted its collection (audit of
  the active-learning loop), or to the coverage cell that prompted it.
- Performance tables ([performance.md](performance.md)): **`run`** (one per request: task, bundle
  version, seeds, input hash, totals), **`op_span`** (one per DAG node in a run: operator, module,
  queue wait, run time, batch size, cache hit, items in and out, errors, and the node's inputs and
  outputs or their hashes when captured), **`bench`** (benchmark
  results per commit and bundle) and **`shadow_diff`** (a candidate's outputs against the live
  bundle's on the same inputs).
- **`embedding`** rows per name and trunk version, with an **HNSW / cosine vector index** per
  version, powering retrieval and `similar`. A candidate trunk's index is built beside the live one
  and swapped in at promote. Embeddings of private names stay in their scenario's layer, like the
  names themselves ([decisions](decisions.md) #35).

### Ingest

Three idempotent paths, all keyed by `(class, algorithm, lang-or-layout, input, variant)` (plus the
teacher, for teachers other than Go) so re-runs never duplicate:

- **`db seed`** — load the `datasets/` reference data.
- **`db sync <registry>`** — pull a registry's name index and metadata (every valid name, with
  popularity), filling the lexicon's existence role.
- **`db import <corpus>`** — ingest an L0 / L0b JSON-lines corpus from any teacher.

The schema lives in **`store/schema.surql`** (SCHEMAFULL, indexed on text / class / language), applied
by **versioned startup migrations**; saved queries live in `store/queries/*.surql`.

### A training set is a query

There is no separate "dataset file" to drift out of sync with the store. **A training set is a
query** against L1, and a **model card stores that query plus the hash of the data the query
returned** — so every model traces to the exact rows it learned from. Every training query excludes
the test split, the held-out Birkbeck pairs and the `gold_case` names, so none leaks into training,
and it never reads scenario-scoped private names ([decisions](decisions.md) #35).
The split is by **source name**, so every variant of a test name stays in test.

## See also

- [orchestration.md](orchestration.md) — collectors, scheduler, job queue, and the lifecycle
  pipeline that drives this loop.
- [networks.md](networks.md) — the L2 models that train on this data.
- [detection.md](detection.md) — how the stored variants and embeddings serve detection.
