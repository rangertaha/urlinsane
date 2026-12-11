# The microkernel

urlinsane-rs is built as a **microkernel**. A small, stable kernel owns only mechanism; everything
concrete — every algorithm, model, store, collector and interface — is a **module** behind a kernel
trait. Extending the system adds a module; it never touches the kernel.

![Kernel and modules](diagrams/kernel.svg)

## What the kernel owns

The kernel is the execution spine. It holds six responsibilities and nothing domain-specific:

- **Registry** — modules self-register at start-up under the trait and capability they implement, so
  the planner can find them by what they *do*, not by name.
- **Planner** — compiles each request into a dataflow **DAG** of typed operators, choosing batch
  sizes and parallel fan-out from a measured cost model; at run time the cost model changes only
  those. Settings that change results (beam widths, the sample-budget split across kinds) are
  pinned in the bundle, and the cost model can only propose new values for the next promote, so a
  pinned bundle gives the same output on any machine.
- **Scheduler** — executes that DAG in topological order, with parallel fan-out and a barrier
  between stages. It opens a span per node, writes the run record, checks each operator's declared
  contracts, and feeds measured costs back to the planner ([performance.md](performance.md)).
  Because operators are pure, the planner can also compile a **one-node plan** or a sub-plan, so any
  single component or network can be run and measured alone
  ([running components alone](performance.md#running-components-alone)).
- **Bus** — the typed channel that carries records between operators and **dispatches each node to a
  module by capability** (this is the Go operators' idea, carried across as the one concept worth
  keeping).
- **Capabilities** — capability grants are the **security boundary**: a module is only reachable
  when the active scenario and the caller's grants both hold the capability that selects it
  ([decisions](decisions.md) #34).
- **Lifecycle** — the run lifecycle: set-up, execution, tear-down, and the recorded stages of the
  training/collection loop.

The kernel depends on nothing concrete. It carries only the core types (`Class`, `Context`,
`NameTree`, `Entity`, `Edit`, `Kind`, `Variant`, `Pair`, `Pattern`), the module traits, and the one audited **canonicalisation** step applied before both
store and detect so the two cannot drift. Canonicalisation emits, with the name, a record of every
fold it applied (zero-width characters, bidi controls, case, NFKC). That record travels to the
judge stage as evidence, so a name that only equals a protected name after a fold is never
silently dropped as an exact match. It has no heavy dependencies.

## The module traits

Every module implements **`Operator`**, the base trait: a node the planner can place in a DAG,
which consumes typed inputs and emits typed records. The concrete module kinds specialise it:

- **`Expert`** (L3) — a lexical expert editor for leaf edits (keyboard, touch, voice, OCR,
  transliteration, semantic, misspelling, phonetic, numeral, visual), conditioned on its resource;
  `edit(leaf, direction, kind, &Context) -> Vec<Edit>`.
- **`ModelType`** (L2) — a neural architecture on `burn`: the encoder (trunk + heads) or the editor.
  These are the neural operators.
- **`Collector`** (L5b) — a data source; `collect(&Context) -> Stream<Record>`.
- **`Store`** (L1) — persistence over SurrealDB: names, the variant graph, scans/findings, vectors.
- **`Scenario`** — a declarative scenario definition: classes, data sources, context features, task, policy and gold set.
- **`Reporter`** — output rendering: text, JSON lines, SARIF.
- **`Transport`** — the wire: gRPC, HTTP+JSON, MCP.
- **`Backend`** — where a request runs: a remote daemon or a pinned offline bundle.

Modules **compile in and self-register** (dynamic loading is a later option). The crate graph
enforces the dependency rule — modules depend only on `kernel` and on lower-layer modules — so the
layering is structural, not a review convention.

## The hybrid ANN+DAG execution model

The engine is **not a fixed pipeline**. The planner compiles **every** request — `generate`,
`detect`, `predict`, a training stage — into a DAG of typed operators, and the scheduler runs it in
topological order with parallel fan-out and a stage barrier. The requests differ only in which
operators the planner wires together.

![Hybrid ANN+DAG execution](diagrams/execution.svg)

Each node is one of two kinds:

- a **neural (ANN) operator** — an inference step: tokenize·tag·parse, the editor (structure or
  leaf level, typo or correct), a lexical expert, the confusability embedding, the intent head, or
  ANN (approximate-nearest-neighbour) retrieval over embeddings; or
- a **deterministic data-orchestration operator** — canonicalise, split, build entity, drop exact,
  trie build and lookup, exact structural keys, hallucination-set lookup, pattern match, reassemble,
  identity filter, fact check, merge, dedupe, tree diff, apply-policy, emit.

The split is the point: neural nodes are drawn in the `--neural` role and data nodes in `--data`,
because mixing learned inference with deterministic orchestration in one schedulable graph is what
the engine is. Every plan has the same three stages (see
[architecture.md](architecture.md#one-pipeline-for-every-task)): **parse → edit → judge**. The detect
path wires: canonicalise → split → build entity → (fan-out) identity edits + fact check on every
name ∥ hallucination-set lookup ∥ [drop exact and allowlisted names → tokenize·tag·parse →
(fan-out) correction beam over the protected-name trie ∥ ANN retrieval + exact keys → merge targets
→ typo forward check + intent head → tree diff + pattern match] → apply-policy → emit.

**Operators never mutate shared state.** Each consumes its inputs and emits typed records on the
bus. That discipline is what makes the hybrid safe to parallelise and to cache: two nodes with no
dependency edge can run at once, and a node's output is a pure function of its inputs. This design
inherits the Go graph engine's scheduling idea, but re-cast as a **neural/symbolic hybrid** rather
than a graph of pure rule functions — the Go version remains only the L0 teacher that generates
training data, never an architectural reference.

## Capability grants as the security boundary

Dispatch by capability is also the security model. A module is invoked only when the active
scenario **holds the capability** that selects it and the authenticated caller is granted it
([decisions](decisions.md) #34). Sensitive modules — for example the gated
`Credential` application — live in their own crate with their own store namespace and are absent
from the default supply-chain build; they become reachable only under a scenario that grants the
capability. Policy (thresholds, severities, allowlists, `--fail-on`) is declarative and separate
from both models and the kernel, so it is tunable and auditable without retraining.

## See also

- [architecture](architecture.md) — the L0–L6 layers as module dependency order and the crate layout.
- [networks](networks.md) — the L2 neural operators, tensor shapes and `Context` conditioning.
- [scenarios](scenarios.md) — the generic engine and the `Scenario` definitions built on it.
