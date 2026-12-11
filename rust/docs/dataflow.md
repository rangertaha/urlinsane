# How data flows through the engine

This is the end-to-end path a request takes — the same substrate serves `generate`, `detect`,
`predict` and training; they differ only in which operators the planner wires together. The example
below is a `detect` request (the inverse direction: *is this name a likely typo of a protected
one?*).

![End-to-end data flow through the engine](diagrams/dataflow.svg)

## The path, step by step

1. **Request in.** A `urlinsane` client or an MCP agent submits a name (or a manifest full of them).
2. **Backend / proto.** The request crosses the `Backend` boundary — to the `urlinsaned` daemon, or
   to an in-process pinned **bundle** (CI/offline). Same code path either way.
3. **Kernel.** The planner compiles the request into a **DAG** of typed operators; the scheduler
   runs them in topological order with parallel fan-out, dispatching each node to its module **by
   capability** over the bus. Operators never mutate shared state — each consumes inputs and emits
   typed records.
4. **The operators** (neural = ANN inference, data = deterministic):
   - `canonicalise + split` *(data)* — Unicode/homoglyph normalisation, punycode, registry rules,
     then structure the name into parts.
   - `encode` *(neural)* — the confusability encoder turns the canonical name into an embedding.
   - `ANN retrieval` *(neural/index)* — nearest protected targets from the vector index, narrowed by
     an edit/n-gram prefilter, scoped per registry.
   - `score` *(neural)* — `P(dependency | target, context)` for each candidate.
   - `intent head` *(neural)* — accidental-looking slip vs. intentionally-crafted construction.
   - `merge + metadata` *(data)* — combine score × intent with signals (download gap, install
     scripts, maintainer change, …).
   - `apply-policy` *(data)* — per-scenario thresholds, severities, allowlists.
   - `emit` *(data)* — a finding with structured evidence → SARIF / JSON / exit code.
5. **The store, throughout.** L1 (SurrealDB) **feeds** the plan — `Context`, the protected-target set
   and candidate retrieval — and **receives** the finding. A `signal` record links the finding back
   to the decision that produced it, which is what closes the learning loop (see
   [orchestration](orchestration.md)).

## Why it looks like this
- One **DAG substrate** for every task keeps the engine small and the execution uniform
  (see [kernel](kernel.md), diagram `execution.svg`).
- **Neural and data operators interleave** — the hybrid ANN+DAG model — so a learned step
  (retrieval, scoring) and a deterministic step (canonicalise, policy) sit in one plan.
- The store is a **participant in the dataflow**, not just a sink: context and candidates flow *in*,
  findings and signals flow *out*.

**See also:** [kernel](kernel.md) · [detection](detection.md) · [networks](networks.md) ·
[data](data.md) · [orchestration](orchestration.md)
