# Architecture

urlinsane-rs is a generic engine for confusable names, built as a **microkernel** with
everything concrete plugged in as a module. Its shape is a layer model, and that model is
first of all a **module dependency ordering**: a lower layer never depends on a higher one.
The kernel sits beside the layers as the execution spine — it compiles each request into a
dataflow DAG of neural and data operators and schedules it; the layers are *what* the
modules do.

## Layers as dependency order

![Layers](diagrams/layers.svg)

Read the stack bottom-to-top. Each layer may use the layers below it and the kernel; it may
never reach upward.

- **L0 — Teacher (Go).** The Go version of urlinsane is the teacher, and nothing else of Go
  is carried over. A `datasets corpus` exporter calls the Go variant generators directly and
  writes a JSON-lines training corpus. It runs outside the Rust code and changes no Go
  behaviour.
- **L0b — Observed.** Mined human typo→fix pairs from public corpora, and consented
  keystroke data (later), in the same corpus format.
- **L1 — Storage.** SurrealDB 4+ (embedded by default): names, packages, the variant graph,
  scans and findings, per-language data, model cards, and the vector index over embeddings.
- **L2 — Neural (`burn`).** The confusability encoder, char seq2seq, edit-op tagger, char
  LM and sequence model, plus the training loop. Knows nothing of typos, classes or
  languages.
- **L3 — Algorithms.** Shared skills with their own networks: keyboard/`<layout>`,
  phonetic/`<lang>`, misspelling/`<lang>`, visual, and later semantic, numeral, transliteration.
- **L4 — Classes.** A network set per string class: `Package`, `Repository`,
  `ContainerImage`, `CiAction`, `Domain`, `Username`, `Email`, … `Entity`, each with an
  intent classifier head.
- **L5 — Services.** `detect`, `scan`, `watch`, `generate`, `predict`, `train`, `evaluate`,
  `promote`, `analyze`, `similar`.
- **L5b — Orchestration.** Collectors, scheduler, job queue and the lifecycle pipeline
  (collect → ingest → train → evaluate → promote).
- **L6 — Interfaces.** The daemon, the client, MCP and the offline bundle, selected per
  scenario.

## Crate layout (microkernel workspace)

The repository is a Cargo workspace. Each module is a crate behind a kernel trait; the layer
it belongs to is noted beside it.

```
rust/
├── Cargo.toml                  workspace
├── crates/
│   ├── kernel/                 registry · planner · scheduler (DAG) · bus · capabilities · lifecycle
│   │                           · Operator/module traits · core types (Class, Context, Variant)
│   │                           · canonicalisation — no heavy deps
│   ├── nn/          (L2)       burn: confusability encoder, seq2seq, editop, charlm, sequence, training
│   ├── store/       (L1)       SurrealDB schema, ingest, queries, vector index
│   ├── collect/     (L5b)      collectors, scheduler, job queue, lifecycle pipeline
│   ├── engine/      (L3–L5)    algorithms, class models, retrieval, detect, generate, predict,
│   │                           evaluate, promote — generic over Scenario
│   ├── scenarios/              built-in bundles: supply-chain, domains, usernames, credential (gated)
│   ├── proto/                  client↔daemon API types + Backend trait (remote | bundle)
│   ├── daemon/                 urlinsaned
│   ├── cli/                    urlinsane (thin client)
│   └── mcp/                    MCP server (hosted in the daemon)
├── models/                     default weights + published detection bundles
├── corpus/                     L0/L0b output (git-ignored)
└── docs/                       diagrams/ + the .md set
```

## The dependency rule

Modules depend only on **`kernel`** and on **lower-layer modules**. The **kernel depends on
nothing concrete** — it owns mechanism only: the module registry, the planner and scheduler
that compile a request into a DAG and execute it, the typed bus that dispatches each node by
capability, the capability grants that form the security boundary, the run lifecycle, and the
one audited canonicalisation step. Everything concrete — `Operator`, `Algorithm`,
`ModelType`, `Collector`, `Store`, `Scenario`, `Reporter`, `Transport`, `Backend` — is a
module behind a kernel trait, compiled in and self-registering. Extending the system never
touches the kernel.

The rule is **enforced by the crate graph and the kernel traits, not just review**: a
lower-layer crate simply does not depend on a higher-layer one, so an upward edge will not
compile.

## Binaries

Two binaries ship:

- **`urlinsaned`** — the daemon. It hosts the store, models, collectors and the learning
  loop, serves the `proto` API and MCP, and runs the scheduler.
- **`urlinsane`** — the thin client. `scan`, `check`, `generate`, `predict`, `analyze`,
  `watch`; `--scenario` picks the scenario and `--backend daemon://… | bundle:<path>` picks
  where it runs. Admin verbs proxy to the daemon.

"urlinsane-rs" is the project, not a binary name.

## See also

- [kernel.md](kernel.md) — the microkernel, module traits, the planner/scheduler and the hybrid ANN+DAG execution model.
- [networks.md](networks.md) — the L2 architectures and how they are instanced per algorithm, language and class.
- [deployment.md](deployment.md) — client / daemon, the `proto` API, the `Backend` trait and offline bundle mode.
