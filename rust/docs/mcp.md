# MCP: the agent interface

AI agents are a **first-class consumer** of urlinsane-rs — not an afterthought bolted onto a CLI.
The **MCP server is the primary agent-facing interface.** Through it an agent can both *use* the
engine (scan a manifest, check a name, generate/predict/explain variants, search similar names,
run analyses) and *teach* it (submit examples, accept or reject findings, trigger training),
without ever touching the `urlinsane` client.

The server is built on **`rmcp` 3.x** (targeting the MCP spec dated 2026-07-28) and is **hosted
in the `urlinsaned` daemon**. Transport is **stdio**, with **streamable HTTP available as a
feature**. Over stdio the agent launches `urlinsane mcp`, a thin bridge that forwards to the daemon
over its local socket, so the agent runs as the local user and the daemon stays long-running. Because it lives in the daemon, every tool resolves against the same store, models and
scenario the rest of the system uses.

Each MCP client authenticates like any API client ([deployment.md](deployment.md#the-daemon--urlinsaned)):
over stdio as the local user who started it, over HTTP with a token. Its identity's grants decide
which tools it sees: USE tools need `use`; TEACH tools need `teach`; `train` and `evaluate` need
`train`; `promote` needs `promote`, which agents do not hold by default.

## USE tools

Read-only and generative calls that *consume* the engine:

| Tool | Purpose |
| --- | --- |
| `scan_manifest` | parse a manifest/lockfile, passed as content (never a path on the daemon's host), and detect over the dependency tree |
| `check_dependency` | one `registry:name` against the protected set |
| `generate` | likely variants of a name; or, given a task `description` and an ecosystem instead of a name, the names LLMs are likely to hallucinate for it (generative kinds), each marked `registered` or `unregistered`. Generative listing is a capability of the scenario, and its unregistered results go only to that scenario's users, since a list of unregistered hallucinations is also a target list ([coverage.md](coverage.md#new-channels)) |
| `predict` | next variants from a name's history (temporal); the `Credential` class only with its capability and an authorisation acknowledgement |
| `correct` | likely intended names for an observed name, each with its kind (open, or against the protected set) |
| `parse` | the name tree: tokens, part-of-string roles and structure |
| `score` | both directions' log-probs for a given pair |
| `classify` | assign a string class |
| `explain` | the structured evidence behind a finding, as a tree diff |
| `similar` | vector search for near-duplicate / confusable names |
| `analyze` | run a saved analysis query, including `coverage` (the class × kind × resource matrix, filterable by class, channel or resource, with the Go baseline as a column) and `performance` (latency and throughput per task, operator and bundle) |
| `patterns` | browse or search the pattern library: the ranked correct → incorrect fragments at a level (char, keystroke, chord, token, structure, identity) and scope (class, registry, language, layout, OS, program), with counts and the pairs that back them ([Overview](overview.md#the-organising-idea-correct--incorrect-permutations)) |
| `keystrokes` | for a name and a layout: the most likely intended keystroke sequence, the ranked typos each with its incorrect keystroke sequence and the pattern that explains it, and the typo risk per position; for an observed typo, the likely correct keystrokes ([keyboard.md](keyboard.md#keystroke-sequences-and-incorrectcorrect-patterns)) |
| `typo_risk` | how mistypable a name is, per layout: the probability mass of its likely slips, and which positions carry it. Useful when choosing a new name, or ranking which protected names to watch most closely |
| `shortcuts` | for an action, OS, layout and program: the correct chord and its risky neighbour chords, ranked, each with the action it triggers and a destructive flag from the scenario's policy; for an observed chord, the likely intended chord; for a whole keymap, a collision report of chords easy to mistype into a destructive one. A user's own keymap is private scenario data ([keyboard.md](keyboard.md#shortcuts-chord-typos-and-suggestions)) |
| `kinds` | list the kind catalogue: each kind's channel, level, expert, classes, teachers and status (`experimental`, `active`, `retired`) |
| `list_models` | enumerate available models and their cards |

The private-name rules under **No bulk reads** below apply to these tools too: `similar`,
`correct` against the protected set and `check_dependency` return protected or private-registry
names only to callers that hold the scenario's read capability.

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
  Capabilities come from the scenario the daemon is configured with and the caller's grants, never
  from a call's arguments. The `Credential` module is not callable unless granted, and its runs
  record no inputs and no captures.
- **Read-only.** No training and no store writes, except the `run` and `bench` records they produce
  and the gated feedback `review_output` records.
- **Bounded.** Each call has limits on time, input size, batch size, beam width and output size,
  the `exhaustive` option is off, and calls are rate-limited. `benchmark` runs as a queued job with
  a per-caller concurrency limit.
- **No bulk reads.** A lexicon lookup answers for the names supplied, and a trie decode or open
  `correct` returns at most its result limit. No tool lists a trie or a lexicon view, and the
  protected set and private-registry names are returned only to callers that hold the scenario's
  read capability.
- **Explicit about models.** A call runs against a pinned bundle, or against the live models only
  when chosen explicitly.
- **Captured only when asked.** Node inputs and outputs may hold user inputs, so they are captured
  only on request (`capture: true`) or by sampling, are stored HMAC-hashed when hashed, and have a
  retention limit. `inspect` on a run without capture returns timings and counts only, and
  `replay` of a run without capture needs the caller to supply the inputs, which are checked
  against the run's input hash ([performance.md](performance.md#reviewing-inputs-and-outputs)).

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
| `review_queue` | fetch the names the tokenizer is least sure of, ordered by impact; scoped to the scenario, and only to its reviewers |
| `feedback` | accept or reject a specific finding |
| `train` | build a training set (a query) and train a candidate |
| `train_status` | progress of a training job |
| `evaluate` | run a candidate against held-out and gold-set data |
| `promote` | publish a passing candidate as a new immutable bundle (needs the `promote` grant) |

## Resources

The server exposes **model cards** as MCP resources: each card names the model's
`(layer, name, resource, class, version)`, the training-set query, and the hash of the data
it was trained on — so an agent can inspect provenance before trusting or promoting a model.

It also exposes the **kind catalogue** (one resource per kind row) and the **coverage matrix** (one
resource per class, listing its cells), so an agent can see where the engine is weak before it
teaches.

## Proposing a new kind

An agent can propose a kind with `propose`: a `kind` row (channel, level, op, roles, intent prior,
expert or constraint query, or identity field and confirm query, classes) plus example pairs. The path is the same as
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
