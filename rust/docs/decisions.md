# Design decisions (ADRs)

Short records of the architectural choices and why. Each is a decision, not code. Status is one of
**adopted**, **minimal** (adopted in a reduced form for now), or **proposed**.

## 1. Generic engine; scenarios are configuration, not forks — *adopted*
The engine learns, generates, predicts and detects variants of *any* named string and is agnostic to
what the strings are. A **scenario** is a declarative bundle (classes, data sources, context
features, task, policy, gold set) layered on the one engine. Supply-chain detection is the flagship
scenario; domain/brand protection, username monitoring and defensive credential hygiene are others.
*Why:* one core to improve and test; adding a use case is config plus maybe a collector, not a new
build. See [scenarios](scenarios.md).

## 2. Microkernel with modules — *adopted*
A small, stable **kernel** owns only mechanism: a module registry, a planner + scheduler, a typed
bus that dispatches by capability, capability grants, and the run lifecycle. Everything concrete is
a **module** behind a kernel trait (`Operator`, `Algorithm`, `ModelType`, `Collector`, `Store`,
`Scenario`, `Reporter`, `Transport`, `Backend`), compiled in and self-registering. *Why:* the system
extends without touching the kernel, and "generic across scenarios" becomes structural. See
[kernel](kernel.md).

## 3. Hybrid ANN + DAG execution — *adopted*
Every request compiles to a dataflow **DAG** of typed operators, scheduled in topological order with
parallel fan-out and a stage barrier. A node is either a **neural (ANN) operator** (confusability
encoder, class seq2seq, intent head, approximate-nearest-neighbour retrieval) or a **deterministic
data-orchestration operator** (canonicalise, split, retrieve, merge, dedupe, score, apply-policy,
emit). Operators never mutate shared state — they consume inputs and emit typed records on the bus.
*Why:* one substrate runs generate/detect/predict/train; the no-mutation rule makes it safe to
parallelise and cache. This inherits the Go graph engine's design, reborn as a neural/symbolic
hybrid. See [kernel](kernel.md).

## 4. Workspace split with a dependency-free `kernel` crate — *adopted* (supersedes "two crates")
The scope spans burn, SurrealDB, rmcp, async IO and HTTP. Crates: `kernel`, `nn`, `store`, `collect`,
`engine`, `scenarios`, `proto`, `daemon`, `cli`, `mcp`. Heavy pieces are feature-gated; each concrete
crate is a module that registers against a kernel trait. *Why:* a consumer pulls only what it needs,
compile times stay sane, and the dependency rule (lower never depends on higher) is enforced by the
crate graph. See [architecture](architecture.md).

## 5. Client–server: `urlinsaned` + `urlinsane`, with an offline bundle mode — *adopted*
The **daemon** owns the heavy state (store, models, collectors, the loop) and serves a stable
`proto` API (gRPC or HTTP+JSON) plus MCP. The **client** is thin. A `Backend` trait abstracts
remote-daemon vs. an embedded, read-only **detection bundle** that runs standalone with no daemon
and no database. *Why:* teams keep models hot and the store in one place, while CI and air-gapped
runs stay self-contained. See [deployment](deployment.md).

## 6. Serving ≠ training; pinned, immutable detection bundles — *adopted*
Detection in CI loads a pinned bundle (weights + target index + thresholds + scenario); SurrealDB is
for training/collection/analysis, never on the detection hot path. The loop builds *candidate*
bundles; `promote` publishes a new immutable version. *Why:* a `--fail-on` gate must be
deterministic and reproducible even though the learning loop changes models over time.

## 7. Contrastive confusability encoder as the backbone — *adopted*
One encoder, trained on the variant graph (real/teacher/observed variants as positive pairs,
unrelated names as negatives), places visually/phonetically/typo-confusable names close together. It
powers both candidate **retrieval** (the ANN index) and much of **scoring**, and is what storage
indexes. *Why:* unifies retrieval, similarity and scoring on one learned representation.

## 8. Retrieval is a first-class stage — *adopted*
Inverse detection cannot score every dependency against every protected target. A blocker/retrieval
stage (ANN over the confusability embedding + an edit-distance/n-gram prefilter, scoped per registry)
makes detection tractable and is a named operator, not an implementation detail.

## 9. Canonicalisation is one audited module — *adopted*
Unicode/homoglyph normalisation, punycode and registry-specific rules (npm, PyPI PEP 503, Go module
paths) live in one `kernel`-level module applied before **both** store and detect. *Why:*
normalisation gaps are a security hole; the two paths must not drift. The confusable skeleton
is stored as a separate field, never substituted for the name: folding a homoglyph into its skeleton
would make a squat an exact match of its target (see [algorithms/hr](algorithms/hr.md)).

## 10. Policy is separate from the model — *adopted*
Models emit scores; thresholds, severities, allowlists and `--fail-on` are declarative per-scenario
policy. *Why:* orgs tune without retraining, and findings stay auditable.

## 11. The loop is periodic retrain-and-promote, not online learning — *adopted*
New data and uncertainty *trigger* a retrain job that yields a candidate bundle, which is gated and
promoted. There are no per-event live weight updates (burn is batch-oriented). *Why:* honest framing;
keeps promotion a controllable, auditable step.

## 12. Loop safety: a frozen gold-set gate — *minimal*
Promotion may never regress a frozen, per-scenario gold set (known-bad positives, popular-legit-
similar hard negatives). *Why:* the teaching/active-learning loop is a poisoning surface; the
gold-set gate is the minimum that makes promotion trustworthy. Source trust tiers, quarantine of
taught data, and anomaly checks are **deferred** (see [roadmap](roadmap.md) open questions).

## 13. Structured evidence is required, not optional — *adopted*
`detect` produces the evidence object (matched target, edit path, intent evidence, popularity gap);
`explain` reads it. *Why:* a finding that can fail a build must say exactly why.

## 14. Agents are first-class, via MCP; teaching cannot edit live models — *adopted*
The MCP server is the primary agent-facing interface: agents *use* the engine and *teach* it, but
taught data flows through the L5 teach → gated `promote` path, never into a live model directly.
*Why:* make the engine agent-usable without making it agent-poisonable. See [mcp](mcp.md).

## 15. Credential/keystroke is a kernel capability — *adopted*
A separate module crate with its own store namespace, dispatched only when the active scenario holds
that capability, and absent from the default supply-chain build. *Why:* a structural boundary, not
just a Cargo feature, for the most sensitive path. See [temporal](temporal.md) §credential guardrails.

## Version notes (as of 2026-12)
- **SurrealDB:** current major is **3.x** (embedded via the `kv-surrealkv` feature). "4+" was the
  original ask but 4.x is not yet released; the docs target 3.x.
- **burn:** **0.22.x**; the CPU backend is **burn-flex** (replaced `burn-ndarray`), GPU/accelerated
  backends go through **CubeCL** (wgpu/cuda), Fusion on by default.
- **rmcp:** **3.x**, targeting the MCP specification dated 2026-07-28.
