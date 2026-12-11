# urlinsane-rs — overview

A one-page overview. Start here, then follow the links. This is a **design** — plans and diagrams,
no code. The Go implementation is not an architectural reference; it is only the **L0 teacher** that
generates training data.

## What we are building
A **generic engine for confusable names** that learns, generates, corrects, predicts and detects
variants of any named string. Its networks **generate** in two directions:
- **Typo** — sample the likely variants of a name (permutations of typos), to find or pre-register
  them.
- **Correction** — sample what an observed name was meant to be, and which kind of edit made it.
  Corrected against the protected names, this is **detection**.
- **Temporal** — the same editor, given a name's history of edits, predicts the next ones.

**Supply-chain attack detection** is the flagship *scenario*; domain/brand protection, username
monitoring and defensive credential hygiene are other scenarios on the same engine. A scenario is a
declarative definition (classes, data sources, context features, task, policy, gold set) — adding one is
config, not an engine change.

## The organising idea: correct ↔ incorrect permutations
Everything the engine does is about **pairs**: a correct form and an incorrect form of something,
and the edits that turn one into the other. The something can be a name, a keystroke sequence, a
shortcut chord, a name's token structure, or the entity a name points at.

- The **typo direction** generates incorrect forms from a correct one, ranked.
- The **correction direction** generates correct forms from an incorrect one, ranked.
- **Detection** is correction against the protected names; **prediction** is the next incorrect
  form in a sequence; **explanation** is the edit script between the two sides.
- Recurring correct → incorrect fragments become a **pattern library**, at every level: `_` → `-`
  (a missed Shift), `ie` ↔ `ei`, `+cli` attached to a core name, `.com` → `.co`, `Cmd+W` →
  `Cmd+Q`, a name moved to a public registry. Patterns are learned from known pairs, applied to
  unseen names, used as features, and cited as evidence.

See [networks.md](networks.md#the-core-types) for the `Pair` and `Pattern` types.

## The core idea
Every task is one pipeline over two types:

```
PARSE  name → canonicalise → split → tokenize · tag · parse  →  NameTree (roles, structure) → Entity
EDIT   editor (typo | correct) · identity, then structure, then leaf edits (lexical experts) · open | trie
       · pattern rules
JUDGE  reassemble → identity filter → fact checks → score · intent → tree diff + patterns → policy → finding
```

- **Name tree.** A name is tokenized, tagged with part-of-string roles (`CORE`, `AFFIX_ECO`,
  `KEYWORD`, `SUFFIX`, …) and parsed into a tree, as in NLP ([tokenizer](tokenizer.md)).
- **Edits at three levels.** The identity level changes what the name points at (registry, owner,
  ref, links). The structure level permutes the tags (swap, same-role substitute, insert, delete,
  re-attach). The leaf level edits characters inside a token. The 32 teacher algorithms are the
  seed kinds of edit, 34 catalogue rows ([algorithms](algorithms/README.md)).
- **Two architectures.** An **encoder** trunk (heads: parse, confusability, alignment, intent) and
  an **editor** (encoder–decoder; both directions; open or trie-constrained decoding), shared across
  a class family and conditioned on the class, with per-class adapters. One **lexical expert** per
  resource-dependent channel (keyboard, touch, voice, OCR, transliteration, semantic, misspelling,
  phonetic, numeral, visual), conditioned on its resource, handles leaf edits
  ([networks](networks.md)).
- **Detection is correct-then-match.** Correct to the trie of protected names, backstop with ANN
  retrieval and exact keys, check forward, then judge intent ([detection](detection.md)).

## How it is built
- **Microkernel.** A small kernel owns only mechanism — a module registry, a planner + scheduler, a
  capability-dispatch bus, and the lifecycle. Everything concrete is a self-registering module.
- **Hybrid ANN + DAG.** Every request compiles to a DAG of typed operators; nodes are neural (ANN)
  operators or deterministic data operators; operators never mutate shared state.
- **Layers L0–L6.** Teacher → observed data → storage → neural → lexical experts → classes → services →
  orchestration → interfaces. Lower never depends on higher.
- **Client/server.** `urlinsaned` holds the heavy state and serves the `proto` API + MCP; `urlinsane`
  is a thin client; a pinned, read-only **bundle** runs standalone for CI and air-gapped use.
- **Agent-first.** The MCP server lets agents use and teach the engine; teaching flows through a
  gated `promote`, never into a live model.

## Coverage beyond the Go version
The Go version covers 5 classes and 32 single-string edits. The Rust plan treats that as the seed:
- **Kinds are data** on five axes (class, channel, level, resource, intent), so adding one is a
  catalogue row, not code.
- **New channels**: touch, voice, OCR, transliteration and semantic, each with an expert and
  offline simulators; Unicode folds on the class editor; LLM hallucination through the editor's
  generative mode.
- **New levels**: identity edits on the entity (dependency confusion, mirrors, repojacking, mutable
  refs, starjacking, maintainer lookalikes) and generative names with no source.
- **New classes**: every major package registry, containers, CI, infrastructure as code, editor and
  browser extensions, the AI supply chain (models, datasets, MCP servers), cloud buckets, identity.
- **Keyboard shortcuts**: a `Shortcut` class on which the keyboard expert ranks mis-chords, with
  the action each triggers and a destructive-action flag, and suggests the intended chord, per OS,
  layout and program keymap ([keyboard](keyboard.md#shortcuts-chord-typos-and-suggestions)).
- **Many teachers** and a measured **coverage matrix** whose gaps drive collection.

See [coverage](coverage.md). Every run is measured per operator, which drives a cost model and
catches regressions ([performance](performance.md)).

## The documents
| Doc | What it covers |
|---|---|
| [architecture](architecture.md) | the layer model and the workspace crate layout |
| [kernel](kernel.md) | the microkernel and the hybrid ANN+DAG execution model |
| [dataflow](dataflow.md) | how a request flows through the engine end to end |
| [networks](networks.md) | the two architectures (encoder, editor), lexical experts, context |
| [tokenizer](tokenizer.md) | tokenizer, part-of-string tagger, name tree and tag permutations |
| [keyboard](keyboard.md) | the keyboard expert: slips over `(key, layer)` pairs on every modifier layer, weighted from known typos |
| [lexicon](lexicon.md) | the tag database: known subdomains, suffixes, domains, package names, affixes, keywords |
| [coverage](coverage.md) | far beyond Go: kind catalogue, channels, identity and generative levels, classes, teachers, coverage matrix |
| [performance](performance.md) | measurements per operator, budgets, cost model, replay, fuzzing, shadow runs |
| [algorithms](algorithms/README.md) | one page per teacher algorithm, walked through from its Go test case |
| [data](data.md) | the teacher, mined human typos, and the SurrealDB store |
| [orchestration](orchestration.md) | collectors, the job queue, and the closed learning loop |
| [detection](detection.md) | supply-chain detection, intent, context, SARIF, bundles |
| [temporal](temporal.md) | drift prediction and the gated credential application |
| [scenarios](scenarios.md) | the generic engine and the scenario definitions |
| [deployment](deployment.md) | daemon, client, and offline bundles |
| [mcp](mcp.md) | the agent-facing MCP interface |
| [decisions](decisions.md) | the architectural decision records |
| [roadmap](roadmap.md) | milestones and open questions |

## First milestones (see [roadmap](roadmap.md) for all)
1. **L0 + L1** — the Go `datasets corpus` exporter and the SurrealDB schema.
2. **L0b + L2** — mine one or two public corpora; the kernel's core types (`NameTree`, `Edit`,
   `Kind`, `Context`, `Pair`); the trunk and its parse heads (name tree) on one class.
3. **Kernel + L2 + L3** — the planner/scheduler + hybrid DAG executor; the editor in both directions
   with trie decoding; the keyboard expert; the pattern library, mined at the char and keystroke
   levels first.
4. **L4 + L5 (first usable release)** — the `Package` class; correct-then-match `detect`; `scan` for
   the main lockfiles; tree-diff evidence; SARIF; pinned bundles.

## Tooling (2026-12)
`burn` 0.22.x (CPU via burn-flex, GPU via CubeCL) · SurrealDB 3.x (`kv-surrealkv`; "4+" not yet
released) · `rmcp` 3.x.
