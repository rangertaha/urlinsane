# urlinsane-rs — design docs

A ground-up Rust rewrite of urlinsane as a **generic engine for confusable names**: it learns,
generates, predicts and detects variants of *any* named string, and is agnostic to what the strings
are. Its flagship use is **supply-chain attack detection** — finding typosquatted and lookalike
packages, repositories, images, CI actions and maintainer accounts — but detection is just one
*scenario* layered on the engine.

This is a **design** (plans and diagrams), not code. Nothing here is compiled. The existing Go
implementation is **not** an architectural reference; it serves only as the **L0 teacher** whose
algorithms generate training data for the Rust neural networks.

![Layers](diagrams/layers.svg)

## Read in this order
1. [Overview](overview.md) — the one-page overview and the map to everything below.
2. [architecture](architecture.md) — the layer model and the workspace crate layout.
3. [kernel](kernel.md) — the microkernel and the **hybrid ANN+DAG execution model** (central doc).
4. [dataflow](dataflow.md) — how a request flows through the engine end to end.

## By topic
- [networks](networks.md) — the two architectures (encoder, editor) and the lexical experts.
- [tokenizer](tokenizer.md) — tokenizer, part-of-string tagger, name tree, tag permutations.
- [keyboard](keyboard.md) — the keyboard expert: `(key, layer)` slips across modifier layers, weighted
  from known typos.
- [lexicon](lexicon.md) — the tag database: known tokens per role, existence checks, tries.
- [coverage](coverage.md) — coverage far beyond the Go version: kinds as data, channels, levels,
  classes, teachers, the coverage matrix.
- [performance](performance.md) — performance measurement, budgets, replay and bug-finding.
- [algorithms](algorithms/README.md) — one page per teacher algorithm, walked through from its Go
  test case.
- [data](data.md) — the teacher, mined human typos, and the SurrealDB store.
- [orchestration](orchestration.md) — collectors, the job queue, and the closed learning loop.
- [detection](detection.md) — supply-chain detection, intent, context, SARIF, pinned bundles.
- [temporal](temporal.md) — predicting how a name drifts over time (and the gated credential use).
- [scenarios](scenarios.md) — the generic engine and the scenario definitions.
- [deployment](deployment.md) — the `urlinsaned` daemon, the `urlinsane` client, and offline bundles.
- [mcp](mcp.md) — the agent-facing MCP interface.
- [decisions](decisions.md) — the architectural decision records.
- [roadmap](roadmap.md) — milestones and open questions.

## At a glance
- **Correct ↔ incorrect permutations.** Everything is a pair of a correct and an incorrect form,
  generated in either direction, explained by an edit script, and generalised into a pattern
  library at every level.
- **Microkernel.** A small kernel owns only mechanism (registry, planner, scheduler, capability
  bus, lifecycle); everything concrete is a self-registering module.
- **Hybrid ANN + DAG.** Every request compiles to a DAG whose nodes are neural (ANN) operators and
  deterministic data operators.
- **One pipeline.** Parse → edit → judge over the name tree; the networks generate typos and
  corrections; detection is correct-then-match.
- **Scenarios, not forks.** A scenario is a declarative definition (classes, sources, context, task,
  policy, gold set) on the one engine.
- **Client/server.** `urlinsaned` holds the state; `urlinsane` is thin; a pinned bundle runs
  standalone for CI.
- **Agent-first.** The MCP server lets agents *use* and *teach* the engine; teaching flows through a
  gated promote path, never into a live model.

## Tooling (as of 2026-12)
- **burn** 0.22.x — training/inference; CPU via **burn-flex**, GPU via **CubeCL** (wgpu/cuda).
- **SurrealDB** 3.x — storage, embedded via the `kv-surrealkv` feature. (A "4+" major was the
  original ask but is not yet released; the docs target 3.x.)
- **rmcp** 3.x — the MCP server (spec 2026-07-28).

## Diagrams
All diagrams live in [`diagrams/`](diagrams/) as hand-authored SVG; the shared visual language is
described in [`diagrams/_style.md`](diagrams/_style.md).
