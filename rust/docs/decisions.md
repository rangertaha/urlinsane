# Design decisions (ADRs)

Short records of the architectural choices and why. Each is a decision, not code. Status is one of
**adopted**, **minimal** (adopted in a reduced form for now), or **proposed**.

## 1. Generic engine; scenarios are configuration, not forks — *adopted*
The engine learns, generates, predicts and detects variants of *any* named string and is agnostic to
what the strings are. A **scenario** is a declarative definition (classes, data sources, context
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
retrieval) or a **deterministic data-orchestration operator** (canonicalise, split, build entity, drop
exact, trie lookup, exact keys, hallucination-set lookup, pattern match, reassemble, identity filter, fact check, merge,
dedupe, tree diff, apply-policy, emit). The operator names follow ADRs 18–27. Operators never mutate shared state — they consume inputs and emit typed records on the bus.
*Why:* one substrate runs generate/detect/predict/train; the no-mutation rule makes it safe to
parallelise and cache. This inherits the Go graph engine's design, reborn as a neural/symbolic
hybrid. See [kernel](kernel.md).

## 4. Workspace split with a dependency-free `kernel` crate — *adopted* (supersedes "two crates")
The scope spans burn, SurrealDB, rmcp, async IO and HTTP. Crates: `kernel`, `nn`, `store`, `collect`,
`engine`, `scenarios`, `credential` (gated, ADR 15), `proto`, `daemon`, `cli`, `mcp`. Heavy pieces are feature-gated; each concrete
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
Detection in CI loads a pinned bundle (trunk, editor, experts and their adapters, the kind
catalogue snapshot, tries with the protected names, the ANN index over their embeddings and the
exact-key maps beside it, FST
lexicon snapshots with the identity facts and hallucination set the scenario's checks read, the
pattern snapshot, thresholds and scenario); SurrealDB is for training, collection and analysis, and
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
Per-registry Unicode normalisation (IDNA UTS #46 for domains, PEP 503 for PyPI, …), punycode and
registry-specific rules (npm, Go module paths) live in one `kernel`-level module applied before **both** store and detect. *Why:*
normalisation gaps are a security hole; the two paths must not drift. The confusable skeleton
is a separate field, never a substitute for the name: folding a homoglyph into its skeleton
would make a squat an exact match of its target (see [algorithms/hr](algorithms/hr.md)). The same
holds for Unicode, case and zero-width folds: "exact match" compares registry identity, never a
folded form.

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

## 20. Two architectures: encoder and editor — *adopted, extended by 30*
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
Existence entries store each registry's **identity key** (PEP 503 for PyPI, case and `-`/`_`
folded for crates.io), and existence matches on it. Private names (internal allowlists, private
registries, the protected set) live in a **scenario-scoped layer** that no shared view or other
scenario's bundle includes.
*Why:* one source of truth for "what is this token" and "does this name exist", instead of lists
scattered across kinds. See [lexicon](lexicon.md).

## 24. Kinds are a data catalogue on five axes — *adopted, refined by 31 and 32*
A kind is a row of a `kind` table: channel, level, operation, roles, intent prior, expert,
constraint query, identity field, confirm query, classes, teachers, status. The Go version's 32 algorithms give the
34 seed rows; new kinds start `experimental` and become `active` through evaluate and promote. *Why:*
coverage must grow far beyond the teacher without code changes. See [coverage](coverage.md).

## 25. Edits act on an entity, at identity, structure and leaf levels — *adopted, extends 18*
The name tree is the core of an `Entity` record (registry, namespace, owner, ref, links,
maintainers). Identity-level edits cover dependency confusion, mirrors, repojacking, scopes, mutable
refs, starjacking, maintainer lookalikes and expired domains; the judge stage confirms them against
lexicon facts (ADR 32). They run on every name, including exact matches of protected names, which
skip only the string branch. *Why:* many supply-chain attacks keep the string and change what it points at.

## 26. Channels have experts; simulators are offline teachers — *adopted*
Each resource-dependent channel (keyboard, touch, voice, OCR, transliteration, semantic, spelling,
sound, numeral, visual) has an expert with the editor's shape; the structure-slip, machine, recall,
encoding and adversarial channels run on the class editor, and LLM hallucination on its generative mode (ADR 27). Simulators (touch,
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
cost model back to the planner. The cost model sets only batch sizes and parallelism at run time;
settings that change results (beam widths, the sample-budget split across kinds) are pinned in the
bundle, and the cost model may only propose new values for the next promote, so measurement never makes a bundle's output depend on the machine. Benchmarks, property tests, fuzzing, differential tests against the
teacher, deterministic replay and shadow runs before promote catch regressions. *Why:* every task is
a DAG, so one instrumentation point covers all of them. See [performance](performance.md).

## 30. Shared models conditioned on class and resource, with adapters — *adopted, extends 20*
The trunk and editor are shared per **class family** (packages, containers and infrastructure, source forges, CI,
extensions, AI supply chain, cloud, identity, web, input and shortcuts) and conditioned on a class token; a class gets a
small low-rank adapter only when its coverage cells show the family model is weak. Each lexical
expert is one model per channel, conditioned on its resource (key geometry for layouts, an
embedding for languages and scripts), with per-resource adapters on the same rule; the shared model
alone is the `_multi` fallback. `models/class/<class>/…` and `models/algo/<expert>/<resource>` keep
their paths and resolve to shared model plus adapter. Weights beyond the default scenario are
memory-mapped and loaded lazily. *Why:* the class list (dozens of registries and platforms) and the
resources (~200 layouts, many languages and scripts) would otherwise mean hundreds of separately
trained models: gigabytes of weights, a training run per model per loop, and bundles too large for
CI. Shared models also give a new class or layout useful output before it has data.

## 31. Kind tokens are compositional and append-only — *adopted, refines 24*
A kind token's embedding is a learned per-id embedding plus embeddings of its row's features
(channel, level, op, roles, expert), and the decoder scores kinds by dot product, so adding a row
changes no tensor shape. The vocabulary is every non-retired row; `experimental` rows are trained
at low weight and masked out of a pinned bundle's decoding and policy. Ids are never reused, and
each bundle freezes its catalogue snapshot. *Why:* "a new kind is a new token" must not mean a
resized output layer in every class editor, nor a token with no meaning until retraining.

## 32. Identity checks are data: a confirm query per identity kind — *adopted, refines 25*
Each identity kind's row names a **confirm query**: the lexicon-fact predicate the judge stage
applies to its proposals. A bundle carries the facts its scenario's confirm queries read; a fact a
bundle does not carry gives `unknown`, not `clean`. *Why:* without it, each identity kind needs its
own judging code, which breaks ADR 24's promise that kinds are rows, and bundle-mode identity checks
would have nothing to read.

## 33. Keyboard slips span layers and are weighted from known typos — *adopted, refines 26*
The keyboard expert's key table has one row per `(key, layer)` output across every modifier layer
(base, Shift, Caps, AltGr, dead keys), so a missed Shift, a neighbour on another layer or a dead-key
slip is one decode step, not a special case. Slips are weighted by a `keyboard_prior` per layout
and family, learned from known typos (mined typo → fix pairs, install errors, consented keystroke
data, confirmed accidental squats where both names are public, per ADR 35), aligned to keystrokes and smoothed from layout to family to a
geometric prior. The priors bias the pointer head, weight the teacher's pairs, check calibration
and give evidence. Layer misses, dead-key slips and layout confusion are new experimental kinds.
*Why:* the Go teacher covers 203 layouts but only neighbour slips on one layer, all equally likely;
layer slips reach separators and digits that registries care about (`_` → `-`), and real typing is
not uniform. See [keyboard](keyboard.md).

## 34. API and MCP authentication and capability grants — *adopted, extends 2*
Every client of the `proto` API and MCP authenticates: a local socket, or the stdio bridge
(`urlinsane mcp`) run by the user who started it, or a token over the network. Each identity maps to capability grants (`use`, `teach`,
`train`, `promote`, and gated modules such as `Credential`), checked at the kernel's capability
boundary; agents do not hold `promote` by default. Capabilities come from the daemon's
configuration and the caller's identity, never from a call's arguments. *Why:* the daemon holds
private names, training and promotion; an unauthenticated or self-selected grant would make the
capability boundary meaningless. See [deployment](deployment.md#the-daemon--urlinsaned) and
[mcp](mcp.md).

## 35. Private names never leave their scenario — *adopted*
Names from private manifests, internal registries, allowlists and the protected set are scenario
data, held in a scenario-scoped layer and readable only with that scenario's capability. They never
enter a training set, a collected `signal`, a shared lexicon view or another scenario's bundle; only
the public target and kind of a confirmed finding feed the loop. Existence checks against public
registries use the local index or FST, never a per-name query, and captured inputs are stored
HMAC-hashed. *Why:* checking an internal name must not disclose it, to a registry, to another
tenant, or to the model. See [detection](detection.md#reproducibility-and-safety) and
[orchestration](orchestration.md#the-closed-loop-both-directions).

## 36. Keyboard shortcuts are a class on the same engine — *adopted, extends 33*
A `Shortcut` class names a chord (`Ctrl+Shift+T`) with `MODIFIER`, `KEY`, `CHORD` and `ACTION` lexicon
roles, and per-program **keymap views** built from `keymap` records (program, OS, version, chord → action,
character- or position-bound; the layout is applied at query time). The keyboard expert, conditioned on OS, layout and keymap, generates the likely
mis-chords of an intended chord, ranked by its `(key, layer)` slip weights, each with the action it
triggers and a destructive-action risk flag; in the correction direction it suggests the chord
that was meant. A "Shortcut safety" scenario and the MCP `shortcuts` tool expose it. *Why:* a
mis-chord is a keyboard slip over a different vocabulary; it needs a class, lexicon data and a
scenario, not a new model or pipeline. See [keyboard](keyboard.md#shortcuts-chord-typos-and-suggestions).

## 37. Correct ↔ incorrect pairs and one pattern library — *adopted*
The engine's unit is the `Pair` (correct, incorrect, edit script, kind, channel, level, context,
probability, teacher), whether the sides are names, keystrokes, chords, trees or entities.
Recurring correct → incorrect fragments at every level live in one `pattern` table, which replaces
`keystroke_pattern`; patterns are mined from aligned pairs, applied as rules, used as features and
cited as evidence. Mining reads the same pairs a training query may read: never gold-set or
test names, and never private scenario data (ADR 35) outside that scenario's own layer; a bundle
freezes its pattern snapshot, and each pattern carries a `status` that follows its kind's, so an
`experimental` pattern is masked like the kind (ADR 31) by a field, not an inference. *Why:* typos, corrections, keystrokes, shortcuts and identity changes are the
same problem at different levels; one type and one library keep them one system. See
[Overview](overview.md#the-organising-idea-correct--incorrect-permutations).

## Version notes (as of 2026-12)
- **SurrealDB:** current major is **3.x** (embedded via the `kv-surrealkv` feature). "4+" was the
  original ask but 4.x is not yet released; the docs target 3.x.
- **burn:** **0.22.x**; the CPU backend is **burn-flex** (replaced `burn-ndarray`), GPU/accelerated
  backends go through **CubeCL** (wgpu/cuda), Fusion on by default.
- **rmcp:** **3.x**, targeting the MCP specification dated 2026-07-28.
