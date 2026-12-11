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
| `generate` | likely variants of a name |
| `predict` | next variants from a name's history (temporal) |
| `correct` | likely intended names for an observed name, each with its kind (open, or against the protected set) |
| `parse` | the name tree: tokens, part-of-string roles and structure |
| `score` | both directions' log-probs for a given pair |
| `classify` | assign a string class |
| `explain` | the structured evidence behind a finding, as a tree diff |
| `similar` | vector search for near-duplicate / confusable names |
| `analyze` | run a saved analysis query |
| `list_models` | enumerate available models and their cards |

## TEACH tools

Calls that *feed* the learning loop:

| Tool | Purpose |
| --- | --- |
| `teach_example` | submit a labelled variant/target example |
| `teach_parse` | correct a name tree: boundaries, roles or attachments |
| `propose` | propose a lexicon entry, role, labelling rule or split grammar (reviewed before it applies) |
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

## Teaching never edits live models

This is the safety boundary, and it is absolute: **a teach call never edits a live model
directly.** Everything an agent teaches flows through the **L5 teach → gated promote** path:

1. `teach_example` / `teach_parse` / `propose` / `feedback` record signal into the store — they do not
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
