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
a **module** behind a kernel trait (`Operator`, `Expert`, `ModelType`, `Collector`, `Store`,
`Scenario`, `Reporter`, `Transport`, `Backend`), compiled in and self-registering. *Why:* the system
extends without touching the kernel, and "generic across scenarios" becomes structural. See
[kernel](kernel.md).

## 3. Hybrid ANN + DAG execution — *adopted*
Every request compiles to a dataflow **DAG** of typed operators, scheduled in topological order with
parallel fan-out and a stage barrier. A node is either a **neural (ANN) operator** (tokenize·tag·parse,
the editor, a lexical expert, the confusability embedding, the intent head, approximate-nearest-neighbour
retrieval) or a **deterministic data-orchestration operator** (canonicalise, split, trie lookup,
exact keys, reassemble, identity filter, merge, dedupe, tree diff, apply-policy, emit). The operator
names follow ADRs 18–21. Operators never mutate shared state — they consume inputs and emit typed records on the bus.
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
Detection in CI loads a pinned bundle (trunk, editor, experts, tries with the protected names, FST
lexicon snapshots, thresholds and scenario); SurrealDB is for training, collection and analysis, and
is never on the **bundle** detection path. In daemon mode the store feeds the plan (Context, tries,
lexicon) and receives findings. The loop builds *candidate*
bundles; `promote` publishes a new immutable version. *Why:* a `--fail-on` gate must be
deterministic and reproducible even though the learning loop changes models over time.

## 7. Contrastive confusability encoder as the backbone — *adopted, narrowed by 18–20*
One encoder, trained on the variant graph (real/teacher/observed variants as positive pairs,
unrelated names as negatives), places visually/phonetically/typo-confusable names close together. It
powers both candidate **retrieval** (the ANN index) and much of **scoring**, and is what storage
indexes. *Why:* unifies retrieval, similarity and scoring on one learned representation. It is now
the confusability head on the class trunk (ADR 20), and retrieval is the detect backstop (ADR 19).

## 8. Retrieval is a first-class stage — *superseded by 19*
Inverse detection cannot score every dependency against every protected target. A blocker/retrieval
stage (ANN over the confusability embedding + an edit-distance/n-gram prefilter, scoped per registry)
makes detection tractable and is a named operator, not an implementation detail. Superseded:
correction constrained to the protected-name trie is now the primary stage, and retrieval is the
backstop beside it (ADR 19).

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
gold-set gate is the minimum that makes promotion trustworthy. Tokenizer and lexicon input is
already held for review until a person approves it ([tokenizer](tokenizer.md#human-input)). Source
trust tiers, quarantine of other taught data, and anomaly checks are **deferred** (see
[roadmap](roadmap.md) open questions).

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
just a Cargo feature, for the most sensitive path. See [temporal](temporal.md#credential-application-gated-scoped).

## 16. Networks generate in both directions — *adopted*
Every generating network takes a direction token: `typo` samples the variants of a name; `correct`
samples the intended name and the kind of edit. The same pairs train both. *Why:* the user asked
for networks that generate permutations of typos *and* corrections; both directions come from one
model and one dataset, and they check each other in `detect`.

## 17. Constrained decoding replaces hand-written enumerators — *adopted*
Closed lists (PSL suffixes, second-level labels, providers, affixes, combo keywords, namespace
conventions, numeral words, one-bit neighbours) become tries the decoder must stay within. The
network still generates and ranks. An `exhaustive` option and the evaluation oracle keep the full
list available. *Why:* one generation mechanism for every kind; the list stays exact, and the network
learns which entries are really used.

## 18. The name tree is the core data type — *adopted*
Every name is canonicalised, split, tokenized, tagged with part-of-string roles and parsed into a
`NameTree`. Variants are `Edit`s on the tree at two levels: **structure** (permute, substitute,
insert, delete, re-attach tags) and **leaf** (characters inside a token). *Why:* every kind acts on
a part of a name. The tree makes the part explicit, lets kinds compose, and gives evidence as a tree
diff. See [tokenizer](tokenizer.md).

## 19. Detection is correct-then-match — *adopted, supersedes 8*
`detect` beam-searches the correction direction constrained to a trie of the protected names, with
ANN retrieval and exact structural keys as a backstop, then a typo-direction forward check, then
intent and policy. *Why:* a correction model knows how people actually mistype, which ranks the
intended target better than similarity; the trie guarantees only real targets come out.

## 20. Two architectures: encoder and editor — *adopted*
Per class, one encoder **trunk** with parse, confusability, alignment and intent heads, and one
**editor** (encoder–decoder over edit scripts). The editor's language-model mode is the char LM and
affix LM; with a history source it is the temporal model. Leaf edits that depend on a keyboard,
language or script route to small **lexical experts** with the same shape. *Why:* fewer model types,
one training loop, shared representations, one decoding routine.

## 21. One pipeline for every task — *adopted*
`generate`, `detect`, `correct`, `predict`, `explain` and `train` are configurations of parse → edit
→ judge, differing only in direction, decoding constraints and judging. *Why:* one engine to build,
test and optimise. See [architecture](architecture.md#one-pipeline-for-every-task).

## 22. Teacher data gaps are filled in the teacher, additively — *adopted*
`datasets corpus` gains a `--whole-host` mode (`"scope": "host"` rows), and `datasets/` gains a
language-tagged homophone file, `ordinal.lst` and `inflection.lst` per language. None of it changes
the Go CLI, output, hashes or stores. *Why:* one teacher, one manifest, one provenance chain.

## 23. A lexicon of tags in L1 — *adopted*
One database of known tokens per part-of-string role (subdomains, suffixes, domains, every valid
package name, affixes, keywords, words, names), with facts per entry, **scoped by class** (registry, class, language and shared layers, resolved
per class). Tries, the protected set,
gazetteer features and existence checks are all queries over it; bundles carry FST snapshots.
*Why:* one source of truth for "what is this token" and "does this name exist", instead of lists
scattered across kinds. See [lexicon](lexicon.md).

## 24. Kinds are a data catalogue on five axes — *adopted*
A kind is a row of a `kind` table: channel, level, operation, roles, intent prior, expert,
constraint query, identity field, classes, teachers, status. The Go version's 32 algorithms are the
seed rows; new kinds start `experimental` and become `active` through evaluate and promote. *Why:*
coverage must grow far beyond the teacher without code changes. See [coverage](coverage.md).

## 25. Edits act on an entity, at identity, structure and leaf levels — *adopted, extends 18*
The name tree is the core of an `Entity` record (registry, namespace, owner, ref, links,
maintainers). Identity-level edits cover dependency confusion, mirrors, repojacking, scopes, mutable
refs, starjacking, maintainer lookalikes and expired domains; the judge stage confirms them against
lexicon facts. *Why:* many supply-chain attacks keep the string and change what it points at.

## 26. Channels have experts; simulators are offline teachers — *adopted*
Each channel (keyboard, touch, voice, OCR, transliteration, semantic, spelling, sound, visual,
machine, LLM hallucination, adversarial) has an expert with the editor's shape. Simulators (touch,
speech round trips, OCR round trips, Unicode folds, LLM harvesting) generate training pairs offline
and are never on the request path. *Why:* one runtime mechanism; new channels are data and training.

## 27. A generative mode for names with no source — *adopted*
The editor with a task description as source generates whole names: `P(name | description,
ecosystem)`. It covers LLM-hallucinated packages and brand-adjacent names. *Why:* slopsquatting has
no source name to edit, and needs its own generate and detect path.

## 28. Many teachers, and a measured coverage matrix — *adopted*
Every training pair records its teacher: the Go teacher, other open tools where licences allow,
simulators, observed typos, real attacks, LLM harvesting, people and agents. A coverage matrix
(class × kind × resource) in L1 records data, quality and Go coverage per cell, and its gaps drive
collection and review. *Why:* coverage is measured, not claimed, and the loop goes where it is weak.

## 29. Performance and correctness are measured by the kernel — *adopted*
The scheduler emits a span per operator, writes run records, checks operator contracts, and feeds a
cost model back to the planner. Benchmarks, property tests, fuzzing, differential tests against the
teacher, deterministic replay and shadow runs before promote catch regressions. *Why:* every task is
a DAG, so one instrumentation point covers all of them. See [performance](performance.md).

## Version notes (as of 2026-12)
- **SurrealDB:** current major is **3.x** (embedded via the `kv-surrealkv` feature). "4+" was the
  original ask but 4.x is not yet released; the docs target 3.x.
- **burn:** **0.22.x**; the CPU backend is **burn-flex** (replaced `burn-ndarray`), GPU/accelerated
  backends go through **CubeCL** (wgpu/cuda), Fusion on by default.
- **rmcp:** **3.x**, targeting the MCP specification dated 2026-07-28.
