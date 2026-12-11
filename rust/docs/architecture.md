# Architecture

urlinsane-rs is a generic engine for confusable names, built as a **microkernel** with
everything concrete plugged in as a module. Its shape is a layer model, and that model is
first of all a **module dependency ordering**: a lower layer never depends on a higher one.
The kernel sits beside the layers as the execution spine — it compiles each request into a
dataflow DAG of neural and data operators and schedules it; the layers are *what* the
modules do.

## One pipeline for every task

Every task runs the same three stages over the same two types, the **name tree** and the **edit**:

```
PARSE                         EDIT                               JUDGE
canonicalise (D)              structure edits (NN, editor)       reassemble (D)
split (D)              →      leaf edits (NN, editor + experts)  →  identity filter (D)
tokenize·tag·parse (NN)       typo | correct · open | trie       score · intent (NN) · policy (D)
```

The tasks differ only in their direction and their targets:

| Task | Edit direction | Decoding | Judge |
|---|---|---|---|
| `generate` | typo | open, or tries for constrained kinds | char LM rank, top N |
| `detect` | correct, then a typo forward check | trie of protected names, plus a backstop | score × intent × metadata → policy |
| `correct` | correct | open | rank |
| `predict` | typo over a history of edit scripts | open | rank |
| `explain` | none (tree diff of a pair) | — | evidence |
| `generate --from <description>` | generative | open | lexicon existence → unregistered names first |
| `detect` (identity) | identity edits on the entity | lexicon facts | existence and fact checks |
| `analyze coverage` | none | — | the coverage matrix |
| `train` | both | teacher forcing | loss |

This is the unification: the services are configurations of one pipeline, not separate engines. See
[networks.md](networks.md) for the two architectures and [tokenizer.md](tokenizer.md) for the tree.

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
- **L1 — Storage.** SurrealDB 3.x (embedded by default): names, packages, the variant graph,
  scans and findings, per-language data, model cards, and the vector index over embeddings.
- **L2 — Neural (`burn`).** Two architectures: the **encoder** (a trunk with heads) and the
  **editor** (an encoder–decoder over edit scripts, both directions, open or trie-constrained
  decoding), plus the training loop. Knows nothing of particular kinds, classes or languages: the
  trained instances are the L3 experts and the L4 class models.
- **L3 — Lexical experts.** Small editors for leaf edits that depend on a resource:
  `keyboard/<layout>`, `touch/<layout>`, `misspelling/<lang>`, `phonetic/<lang>`,
  `voice/<lang>`, `numeral/<lang>`, `semantic/<lang>`, `visual/<script>`, `ocr/<script>` and
  `translit/<from>-<to>`, each with a `_multi` fallback. One per channel in the
  [coverage model](coverage.md#new-channels).
- **L4 — Classes.** Per string class (`Package`, `Repository`, `ContainerImage`, `CiAction`,
  `Domain`, `Username`, `Email`, … `Entity`): one trunk with parse, confusability, alignment and
  intent heads; one editor; the class vocabularies (tries); and per-registry rules.
- **L5 — Services.** Configurations of the one pipeline: `generate`, `detect`, `correct`,
  `predict`, `explain`, `scan`, `watch`, `train`, `evaluate`, `promote`, `analyze`, `similar`.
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
│   │                           · Operator/module traits · core types (Class, Context, NameTree,
│   │                             Edit, Variant)
│   │                           · canonicalisation — no heavy deps
│   ├── nn/          (L2)       burn: encoder (trunk + heads), editor, trie-constrained decoding,
│   │                           training
│   ├── store/       (L1)       SurrealDB schema, ingest, queries, vector index
│   ├── collect/     (L5b)      collectors, scheduler, job queue, lifecycle pipeline
│   ├── engine/      (L3–L5)    parse · edit · judge stages; lexical experts; class models and
│   │                           vocabularies; services as pipeline configurations — generic over
│   │                           Scenario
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
one audited canonicalisation step. Everything concrete — `Operator`, `Expert`,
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
- **`urlinsane`** — the thin client. `scan`, `check`, `generate`, `predict`, `parse`, `analyze`,
  `watch`; `--scenario` picks the scenario and `--backend daemon://… | bundle:<path>` picks
  where it runs. Admin verbs proxy to the daemon.

"urlinsane-rs" is the project, not a binary name.

## See also

- [kernel.md](kernel.md) — the microkernel, module traits, the planner/scheduler and the hybrid ANN+DAG execution model.
- [networks.md](networks.md) — the L2 architectures and how they are instanced per algorithm, language and class.
- [deployment.md](deployment.md) — client / daemon, the `proto` API, the `Backend` trait and offline bundle mode.
