# urlinsane-rs — overview

A one-page overview. Start here, then follow the links. This is a **design** — plans and diagrams,
no code. The Go implementation is not an architectural reference; it is only the **L0 teacher** that
generates training data.

## What we are building
A **generic engine for confusable names** that learns, generates, predicts and detects variants of
any named string. It works in three directions:
- **Forward** — generate the likely typos of a protected name (to find or pre-register them).
- **Inverse** — decide whether a given name is a likely typo of a protected one, and which. This is
  **detection**.
- **Temporal** — given a name's history, predict how it drifts next.

**Supply-chain attack detection** is the flagship *scenario*; domain/brand protection, username
monitoring and defensive credential hygiene are other scenarios on the same engine. A scenario is a
declarative bundle (classes, data sources, context features, task, policy, gold set) — adding one is
config, not an engine change.

## How it is built
- **Microkernel.** A small kernel owns only mechanism — a module registry, a planner + scheduler, a
  capability-dispatch bus, and the lifecycle. Everything concrete is a self-registering module.
- **Hybrid ANN + DAG.** Every request compiles to a DAG of typed operators; nodes are neural (ANN)
  operators or deterministic data operators; operators never mutate shared state.
- **Layers L0–L6.** Teacher → observed data → storage → neural → algorithms → classes → services →
  orchestration → interfaces. Lower never depends on higher.
- **Client/server.** `urlinsaned` holds the heavy state and serves the `proto` API + MCP; `urlinsane`
  is a thin client; a pinned, read-only **bundle** runs standalone for CI and air-gapped use.
- **Agent-first.** The MCP server lets agents use and teach the engine; teaching flows through a
  gated `promote`, never into a live model.

## The documents
| Doc | What it covers |
|---|---|
| [architecture](architecture.md) | the layer model and the workspace crate layout |
| [kernel](kernel.md) | the microkernel and the hybrid ANN+DAG execution model |
| [dataflow](dataflow.md) | how a request flows through the engine end to end |
| [networks](networks.md) | the neural model types and how they work |
| [algorithms](algorithms/README.md) | one page per teacher algorithm: how each becomes a learned edit kind |
| [data](data.md) | the teacher, mined human typos, and the SurrealDB store |
| [orchestration](orchestration.md) | collectors, the job queue, and the closed learning loop |
| [detection](detection.md) | supply-chain detection, intent, context, SARIF, bundles |
| [temporal](temporal.md) | drift prediction and the gated credential application |
| [scenarios](scenarios.md) | the generic engine and the scenario bundles |
| [deployment](deployment.md) | daemon, client, and offline bundles |
| [mcp](mcp.md) | the agent-facing MCP interface |
| [decisions](decisions.md) | the architectural decision records |
| [roadmap](roadmap.md) | milestones and open questions |

## First milestones (see [roadmap](roadmap.md) for all)
1. **L0 + L1** — the Go `datasets corpus` exporter and the SurrealDB schema.
2. **L0b + L2** — mine one or two public corpora; prove the training pipeline on one class.
3. **Kernel + L2 + L3** — the planner/scheduler + hybrid DAG executor; the confusability encoder;
   the keyboard model.
4. **L4 + L5 (first usable release)** — the `Package` class, inverse `detect`, `scan` for the main
   lockfiles, SARIF, pinned bundles.

## Tooling (2026-12)
`burn` 0.22.x (CPU via burn-flex, GPU via CubeCL) · SurrealDB 3.x (`kv-surrealkv`; "4+" not yet
released) · `rmcp` 3.x.
