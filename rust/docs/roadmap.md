# Roadmap

Milestones are bottom-up vertical slices: each one is usable on its own and builds on the layers
below it (see [architecture](architecture.md) for the layer model). This is a plan, not a schedule —
no dates.

## Milestones

1. **L0 + L1 — data spine.** The additive Go `datasets corpus` exporter and its manifest; the
   SurrealDB schema; the [lexicon](lexicon.md) (`lex`, `lex_fact`, class views) seeded from
   `datasets/`; the `kind` table seeded with the 34 teacher kinds; a teacher on every pair;
   `db seed`, `db import`, `db sync` (crates, npm, PyPI).
2. **L0b + L2 — prove the pipeline.** The `mine` tool for one or two public correction corpora; the
   `kernel` crate's core types (`NameTree`, `Edit`, `Kind`, `Context`, `Pair`); the training loop, the `ModelStore`, and the **trunk + parse heads** (tokenizer, part-of-string
   tagger, name tree) trained on one class end to end, with its split grammar, role catalogue,
   labelling rules and gold parses.
3. **Kernel + L2 + L3 — the engine core.** The planner/scheduler and the hybrid ANN+DAG executor;
   the **editor** in both directions with open and trie-constrained decoding and compositional kind
   tokens; the keyboard expert, conditioned on key geometry over `(key, layer)` pairs on every
   modifier layer, with `keyboard_prior` weights learned from known typos, trained on QWERTY first
   ([keyboard.md](keyboard.md)). The **pattern library**: the `Pattern` type, the `pattern` table
   and a mining job over the edit scripts of aligned pairs, at the `char` and `keystroke` levels
   first, used as expert features and rules; `urlinsane keystrokes` and `patterns`
   ([decisions](decisions.md) #37). Alongside it, **tracing and metrics** from the first
   request: the `run` and `op_span` records, benchmarks and replay of a run from its seeds and
   input hash ([performance.md](performance.md)).
4. **L4 + L5 — first usable release.** The `Package` class (crates, npm, PyPI): trunk, editor,
   vocabularies and intent head; `generate`; **correct-then-match** `detect` with the backstop and
   forward check (the bundle carries the ANN index over the protected names); `check` and `scan` for `Cargo.lock`, `package-lock.json`, `requirements.txt`;
   tree-diff evidence; SARIF; pinned bundles with FST lexicon snapshots. Before the release:
   **benchmark regression gates in CI** and **fuzzing** of the parsers, canonicalisation and
   manifest readers.
5. **L3 — more experts.** Misspelling, phonetic and numeral experts, each one shared model
   conditioned on language, with adapters for the first few languages where their cells need them;
   more keyboard layouts as geometry tables; the visual (homoglyph) expert; the new `datasets/` files (tagged
   homophones, ordinals, inflections).
6. **L4 + L5 — more classes.** Family models conditioned on class, with per-class adapters
   ([decisions](decisions.md) #30); `Domain` (with the teacher's `--whole-host` mode), `Repository`,
   `ContainerImage`, `CiAction`, the maintainer classes, more ecosystems; `evaluate` + `promote` with
   the gold-set gate.
7. **L6 — client/server.** The daemon, the `proto` API and the `Backend` split (daemon vs. bundle);
   authentication of every API and MCP client and its capability grants ([decisions](decisions.md)
   #34);
   the `urlinsane mcp` stdio bridge; MCP use tools first (including `keystrokes` and `patterns`),
   then teach tools and feedback; `parse` / `teach parse`, `propose` and the
   review queue.
8. **L1 + L5 — similarity.** Embeddings at scale, vector search, and the `analyze` queries.
9. **L5b — close the loop.** Collectors (including the lexicon sources) behind the job queue and the full
   collect → train → evaluate → promote pipeline (manual, then scheduled via `serve`); confirmed
   findings/lookups become training signal, and uncertainty/coverage schedules targeted collection.
   Pattern mining runs in the loop at every level (`token`, `structure`, `identity` added), and
   patterns are evaluated and versioned with the bundle.
   **Shadow runs** of each candidate against the live bundle before `promote`, stored as
   `shadow_diff`.
10. **L5 — online checks.** DNS/whois/HTTP/registry/profile lookups and `watch` on registry feeds.
11. **Temporal track.** The editor's sequence mode and `predict`, first for package name-drift; the gated
    `Credential` application behind its capability/feature, outside the default build.
12. **Performance + release.** Batching, threads, quantisation, release builds.

### Coverage track

After the first release, coverage grows past the Go teacher in steps
([coverage.md](coverage.md)). Each step is data plus, at most, a collector or simulator.

13. **Catalogue and matrix.** The kind lifecycle, `experimental` → `active` via `evaluate` +
    `promote`, over the `kind` table seeded in milestone 1; the `teacher` table with manifests and licence records; the `coverage`
    matrix in L1 with the Go baseline column; `analyze coverage` and MCP `kinds`; coverage-driven
    collection ([orchestration.md](orchestration.md#coverage-driven-collection)).
14. **Identity level.** The `entity` record, the identity facts in the lexicon, confirm queries
    on the identity kinds, and the facts a bundle carries for them. **Dependency
    confusion** (`identity.registry`) first, then scope, ref mutability, starjacking, repojacking,
    mirror, maintainer and expired-domain checks ([detection.md](detection.md#identity-level-checks)).
15. **New channels via simulators.** Touch and swipe, voice, OCR, transliteration and semantic
    experts, each trained from its simulator and kept `experimental` until observed or real-attack
    data backs it. The experimental keyboard kinds `keyboard.layer_miss`, `keyboard.dead_key` and
    `keyboard.layout_confusion`, backed by observed slips ([keyboard.md](keyboard.md#kinds)).
16. **Generative kinds.** LLM harvesting, the editor's generative mode, `generate` from a
    description, and the hallucination check in `detect` and `watch`; brand-adjacent names.
17. **Class expansion waves.** More package registries (Go modules, Maven Central, NuGet,
    Packagist, and the rest) → containers, CI and IaC → extensions → AI supply chain (models,
    datasets, MCP servers) → cloud buckets and identity. Each class ships with its lexicon view and
    existence collector ([scenarios.md](scenarios.md#more-scenarios-on-the-same-engine)).
18. **Keyboard shortcuts.** The `Shortcut` class, `keymap` records and keymap views for the main
    OSes and programs; `chord`-level patterns; ranked mis-chords with the action each triggers and a destructive-action
    flag, chord suggestions, the "Shortcut safety" scenario and the MCP `shortcuts` tool
    ([keyboard.md](keyboard.md#shortcuts-chord-typos-and-suggestions), [decisions](decisions.md) #36).

## Open questions
- **Detection ground truth:** malicious-package advisories (e.g. OSV `MAL-`) as positives, popular
  similar-but-legit pairs (`react`/`preact`) as hard negatives — to vet and choose.
- **Thresholds:** the precision target and the default CI `--fail-on` severity.
- **Intent labelling:** the policy for boundary cases (a real typo that is also a registered squat).
- **Mining:** which public correction corpora to mine first, and their licences.
- **Keystroke data:** whether a consented dataset is worth the complexity, and its gating.
- **Credential corpora:** which public breach corpora are acceptable, and the exact de-identifying
  ingest that guarantees no plaintext is tied to an identity.
- **Keyboard geometry:** the key tables are exported from the Go layouts (`pkg/kb`,
  [keyboard.md](keyboard.md#the-layers)); open only for layouts the Go version lacks.
- **Phonetics:** an open pronunciation dictionary, or learn only from homophone pairs.
- **Language coverage:** which languages and layouts earn their own adapters first; which weights
  embed vs. memory-map (the binary-size budget).
- **Weight storage:** SurrealDB blobs vs. files the model cards point to.
- **Promotion:** whether `promote` always requires human confirmation.
- **Deferred loop-safety:** source trust tiers, quarantine of taught data other than tokenizer and
  lexicon input, anomaly checks (beyond the minimal gold-set gate — see [decisions](decisions.md) #12).
- **MCP transport:** token issuance and rotation for MCP over HTTP beyond localhost (authentication
  and grants themselves are [decisions](decisions.md) #34).
- **Scheduler:** embedded-only vs. a separate worker binary, and how work is partitioned.
- **Throughput:** the CPU throughput target; where default models/bundles are built and versioned.
- **Teacher licences:** for other tools' outputs, and for the OCR and speech models used as
  simulators.
- **Simulator-only cells:** how much observed or real-attack data a kind needs before it becomes
  active.
- **LLM harvesting:** which models, how often, and keeping it to synthetic task descriptions so no
  customer prompt leaks.
- **Identity facts:** ownership and ref history for registries that do not expose them.
- **Bundle size:** per-scenario bundles that carry only their classes' views and experts as classes
  multiply.

**See also:** [decisions](decisions.md) · [architecture](architecture.md)
