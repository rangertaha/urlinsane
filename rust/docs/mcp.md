# MCP: the agent interface

AI agents are a **first-class consumer** of urlinsane-rs — not an afterthought bolted onto a CLI.
The **MCP server is the primary agent-facing interface.** Through it an agent can both *use* the
engine (scan a manifest, check a name, generate/predict/explain variants, search similar names,
run analyses) and *teach* it (submit examples, accept or reject findings, trigger training),
without ever touching the `urlinsane` client.

The server is built on **`rmcp` 3.x** (targeting the MCP spec dated 2026-07-28) and is **hosted
in the `urlinsaned` daemon**. Transport is **stdio**, with **streamable HTTP available as a
feature**. Because it lives in the daemon, every tool resolves against the same store, models and
scenario the rest of the system uses.

## USE tools

Read-only and generative calls that *consume* the engine:

| Tool | Purpose |
| --- | --- |
| `scan_manifest` | parse a manifest/lockfile and detect over the dependency tree |
| `check_dependency` | one `registry:name` against the protected set |
| `generate` | likely variants of a name; or, given a task `description` and an ecosystem instead of a name, the names LLMs are likely to hallucinate for it (generative kinds), each marked `registered` or `unregistered` |
| `predict` | next variants from a name's history (temporal) |
| `correct` | likely intended names for an observed name, each with its kind (open, or against the protected set) |
| `parse` | the name tree: tokens, part-of-string roles and structure |
| `score` | both directions' log-probs for a given pair |
| `classify` | assign a string class |
| `explain` | the structured evidence behind a finding, as a tree diff |
| `similar` | vector search for near-duplicate / confusable names |
| `analyze` | run a saved analysis query, including `coverage` (the class × kind × resource matrix, filterable by class, channel or resource, with the Go baseline as a column) and `performance` (latency and throughput per task, operator and bundle) |
| `kinds` | list the kind catalogue: each kind's channel, level, expert, classes, teachers and status (`experimental`, `active`, `retired`) |
| `list_models` | enumerate available models and their cards |

## Components and performance tools

An agent can run one part of the engine alone and measure it
([performance.md](performance.md#running-components-alone)):

| Tool | Purpose |
| --- | --- |
| `list_components` | the operators, networks, experts and tries in the active bundle, with their capabilities and versions |
| `run_component` | run one operator or network on given inputs and return its typed outputs plus timings: parse a name; the editor in `typo`, `correct` or generative mode, with kind, beam and trie options; one expert; a trie decode; a lexicon lookup; the intent head; the judge stage on a pair |
| `run_plan` | run a sub-plan: a chosen sequence of operators (for example parse → edit without judge), compiled by the kernel |
| `benchmark` | run a component or task over a fixed or supplied input set at given batch sizes; returns p50, p95 and p99 latency, throughput, peak memory and cache hit rate, compared with its budget and the last `bench` record |
| `trace` | per-node timings and counts for one run, by run id: operator, module, queue wait, run time, batch size, cache hits, items in and out |
| `replay` | re-run a recorded run, or a single node, from its recorded inputs |
| `inspect` | for a run id, or one node in it, the typed inputs and outputs at that node: the name tree, the edit scripts with their kind and log-probs, the top-k alternatives the decoder considered, which trie constrained each step, expert routing, the intent score, and the judge decision and evidence ([performance.md](performance.md#reviewing-inputs-and-outputs)) |
| `diff_runs` | compare two runs, or two bundles on the same input, node by node: outputs, scores and timings |
| `review_output` | mark a node's output or a finding correct or wrong, with a reason. It becomes feedback, a `parse_example` or a gold-set candidate through the gated review path, never a live model change |

These tools follow the same rules as the rest:

- **Capability-gated.** A component is callable only if the active scenario holds its capability.
  The `Credential` module is not callable unless granted.
- **Read-only.** No training and no store writes, except the `run` and `bench` records they produce.
- **Bounded.** Each call has limits on time, input size and batch size, and calls are rate-limited.
- **Explicit about models.** A call runs against a pinned bundle, or against the live models only
  when chosen explicitly.
- **Captured only when asked.** Node inputs and outputs may hold user inputs, so they are captured
  only on request (`capture: true`) or by sampling, can be stored hashed, and have a retention
  limit. `inspect` on a run without capture returns timings and counts only.

The CLI equivalents are `urlinsane exec <component>`, `urlinsane bench`, `urlinsane replay`,
`urlinsane inspect <run> [--node <id>]`, `urlinsane diff <runA> <runB>`, and `--profile` and
`--capture` on any verb.

## TEACH tools

Calls that *feed* the learning loop:

| Tool | Purpose |
| --- | --- |
| `teach_example` | submit a labelled variant/target example |
| `teach_parse` | correct a name tree: boundaries, roles or attachments |
| `propose` | propose a lexicon entry, role, labelling rule, split grammar or **kind** (reviewed before it applies) |
| `review_queue` | fetch the names the tokenizer is least sure of, ordered by impact |
| `feedback` | accept or reject a specific finding |
| `train` | build a training set (a query) and train a candidate |
| `train_status` | progress of a training job |
| `evaluate` | run a candidate against held-out and gold-set data |
| `promote` | publish a passing candidate as a new immutable bundle |

## Resources

The server exposes **model cards** as MCP resources: each card names the model's
`(layer, name, lang-or-layout, class, version)`, the training-set query, and the hash of the data
it was trained on — so an agent can inspect provenance before trusting or promoting a model.

It also exposes the **kind catalogue** (one resource per kind row) and the **coverage matrix** (one
resource per class, listing its cells), so an agent can see where the engine is weak before it
teaches.

## Proposing a new kind

An agent can propose a kind with `propose`: a `kind` row (channel, level, op, roles, intent prior,
expert or constraint query or identity field, classes) plus example pairs. The path is the same as
for any other proposal:

1. A person approves the proposal. The row is added with status **`experimental`**.
2. The next `train` learns it at a low sampling weight. Its pairs record their teacher (the agent).
3. `evaluate` fills its coverage cells. An experimental kind never affects a pinned bundle's policy.
4. `promote` makes it **`active`** only if its cells pass the gold-set gate and it has observed or
   real-attack data, not only simulator or agent pairs ([coverage.md](coverage.md#the-kind-catalogue)).

## Teaching never edits live models

This is the safety boundary, and it is absolute: **a teach call never edits a live model
directly.** Everything an agent teaches flows through the **L5 teach → gated promote** path:

1. `teach_example` / `teach_parse` / `propose` / `feedback` / `review_output` record signal into the store — they do not
   change any weights. Proposals and agent-taught parses stay quarantined until a person approves
   them ([tokenizer.md](tokenizer.md#human-input)).
2. `train` produces a **candidate** model from a training set; the live model is untouched.
3. `evaluate` runs the candidate against held-out data and the frozen, per-scenario **gold set**.
4. `promote` publishes only if the gate passes, and even then as a **new immutable bundle
   version** — it replaces nothing in place.

An agent therefore **cannot poison the live model**: the worst a bad teach can do is produce a
candidate that fails the gold-set gate and is never promoted. (Deeper loop-safety — source trust
tiers and anomaly checks — is deferred; see the roadmap's open questions.)

## See also

- [deployment.md](deployment.md) — the daemon that hosts this server, and the `Backend` split.
- [orchestration.md](orchestration.md) — the collect → train → evaluate → promote lifecycle teach
  tools feed.
- [kernel.md](kernel.md) — capabilities and the gating that keeps teaching from reaching live
  models.
- [coverage.md](coverage.md) — the kind catalogue, generative kinds and the coverage matrix.
- [performance.md](performance.md) — runs, spans, benchmarks and the data behind `trace` and `replay`.
