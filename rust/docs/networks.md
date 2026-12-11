# The networks and how they work

urlinsane-rs has **two architectures**, and every network in the system is an instance of one of
them:

- an **encoder**: a shared trunk over a name's characters and its tree, with small task heads;
- an **editor**: an encoder–decoder that generates **edit scripts** on a name tree, in either
  direction.

What the many networks have in common is one input type, the **name tree** (see
[tokenizer.md](tokenizer.md)), and one output type, the **edit**. That shared shape is what lets one
engine generate, correct, detect and predict for any class of string.

![Model types](diagrams/networks.svg)

## The core types

These live in the `kernel` crate, so every module speaks them.

- **`NameTree`**: the parsed name. Tokens with spans, roles and separators are the leaves; phrases
  (`NAME`, `HOST`, `REGISTRABLE`, `CORE_PHRASE`, `SUFFIX`, …) are the nodes; labelled edges
  (`part_of`, `attaches_to`, `modifies`, `compound`) join them.
- **`Entity`**: the name, and its name tree once parsed, plus what the name points at: class, registry, namespace, owner,
  version or ref, links, maintainers, creation time and signals ([coverage.md](coverage.md#new-levels-identity-and-generative)).
- **`Edit`**: one change to an entity:
  `{ level: leaf | structure | identity | generative, op, node_or_field, kind, before, after }`. A
  generative edit has no source and produces a whole new name.
  For example, `{ structure, insert, CORE_PHRASE, namespace.affix, —, AFFIX_ROLE "cli" }`, or
  `{ leaf, transpose, CORE "requests", edit.transpose, "ue", "eu" }`.
- **`Variant`**: a tree, the edit script that produced it from its source, the direction, the
  log-prob, and the evidence.
- **`Pair`**: the unit everything learns from and produces: `{ correct, incorrect, edit script,
  kind, channel, level, context, probability, teacher }`. The two sides can be names, keystroke
  sequences, chords, trees or entities. Training data, generated typos, corrections and findings
  are all pairs; only the known side and the direction differ.
- **`Pattern`**: a recurring correct → incorrect fragment, at any level (characters, keystrokes,
  chords, tokens, structure, identity), with its counts per context, rank, teachers and a `status`
  that follows its kind's status (experimental patterns are masked like experimental kinds). Patterns
  are mined from aligned pairs, applied as rules to unseen inputs, fed to the networks as
  features, and cited as evidence.
- **`Context`**: class, ecosystem and registry, target embedding, co-occurring names, language and
  script, input surface, requested kind and direction, the name tree's role sequence, pattern
  matches, and lexicon facts
  ([context conditioning](#context-conditioning)).
- **`Kind`**: a row of the **kind catalogue**, which is data: channel, level, operation, roles,
  intent prior, expert, constraint query, identity field, confirm query, classes, teachers and
  status ([coverage.md](coverage.md#the-kind-catalogue)). The editor's kind vocabulary is every
  row that is not `retired`: `experimental` rows are trained at low weight but masked out of a
  pinned bundle's decoding and policy. Kind ids are append-only and never reused, and each
  bundle freezes its catalogue snapshot ([kind tokens](#architecture-2-the-editor)).
- **Confirm query**: for an identity kind, the lexicon-fact predicate the judge stage applies to
  confirm a proposal (for example "exists only on the public registry, or first seen there
  recently"), so identity checks are data like the kinds themselves ([decisions](decisions.md) #32).

## Architecture 1: the encoder

A bidirectional transformer over characters. Each character's input is its char embedding, plus
its leaf **role**, its **path** to the tree root, the separator before it, its **gazetteer
features** (which [lexicon](lexicon.md) roles its span matches), and position. The role and path
come from the parse, so on the parse pass itself only the `split` roles are known. `Context`
is a prefix token. Shape: `[B, L] chars (+ tree features) → [B, L, d]`, with a pooled `[B, d]`.

Each class has a **trunk** (`models/class/<class>/trunk`) shared by the heads below. The path
resolves to its **class family's** shared trunk (packages, containers and infrastructure, source forges, CI,
extensions, AI supply chain, cloud, identity, web, input and shortcuts), conditioned on a class token in `Context`, plus
a small per-class low-rank adapter where the class has enough data to earn one
([decisions](decisions.md) #30). A new class starts on the family model with no adapter. The heads
are:

| Head | Output | Shape | Used for |
|---|---|---|---|
| **Parse** (gap, role, arc) | boundaries and separators, roles, a dependency tree | `[B, L−1, 5]`, `[B, T, R]`, `[B, T, T+1, E]` | building the `NameTree` ([tokenizer.md](tokenizer.md)) |
| **Confusability** | an L2-normalised embedding, trained contrastively | `[B, e]` | ANN retrieval, `similar`, the confusability score |
| **Alignment** (the edit-op tagger) | edit op per position of an aligned pair | `[B, L, ops]` | tree-diff evidence and `explain` |
| **Intent** | `P(intentional \| variant, target, context)` | `[B, 1]` | risk scoring |

Sharing one trunk means the parse, the embedding and the intent judgement all see the same
representation of a name. It also means a class costs two encoder passes (one to parse, one over
the parsed tree), not four.

## Architecture 2: the editor

![The editor](diagrams/editor.svg)

An encoder–decoder that generates edit scripts. Its encoder is the class trunk. Its decoder emits a
sequence of tokens: a **direction** token, a **kind** token, then the edit as either tag tokens
(structure level) or characters (leaf level). Each class's editor sits at
`models/class/<class>/editor`, which resolves, like the trunk, to the family editor plus the
class adapter.

**Two directions, trained from the same pairs:**

- `typo`: `P(variant | name, kind, context)`. Sample the likely variants of a name. Used by
  `generate`, by `predict`, and by the forward check in `detect`.
- `correct`: `P(kind, intended | observed, context)`. Sample what an observed name was meant to be.
  The kind comes first, so a correction also says which kind of variant it was. Used by `detect`,
  `correct` and `explain`.

A teacher pair `name → variant` is a typo example and, flipped, a correction example. An observed
human `typo → fix` pair is a correction example and, flipped, a typo example.

**Three levels:**

- **Identity:** the decoder's vocabulary is entity fields and their values: another registry, a
  mirror, an owner, a scope, a ref, a link, a maintainer. The judge stage confirms each identity
  edit against the lexicon's facts.
- **Structure:** the decoder's vocabulary is tags and edit operations over the tree: swap siblings,
  substitute a same-role token, insert or delete a role, re-attach a subtree.
- **Leaf:** the decoder's vocabulary is characters, for edits inside one token.

A request runs identity, then structure, then leaves, so combined variants (an inserted affix plus a
slip in the core, published on another registry) come out of one model.

**Two decoding modes:**

- **Open:** free sampling or beam search, masked by the class charset.
- **Constrained:** the slot being generated is decoded through a **trie**. The trie holds the PSL
  suffixes, second-level labels, delegating providers, subdomain labels, the class's affix and
  keyword vocabulary, numeral words, or one-bit neighbours. On `detect` it holds the **protected
  names** themselves. The network's probabilities rank the trie's entries, and it cannot emit
  anything outside it.

**Other modes of the same editor:**

- **Language model (no source):** the decoder alone scores a string's plausibility. This is the
  **char LM** that ranks and dedupes candidates. Over token sequences it is the **affix LM** that
  learns the affix and keyword vocabulary from registry names.
- **Sequence (history as source):** the source is a name's ordered history of edit scripts, and
  the target is the next one. This is the temporal model behind `predict` ([temporal.md](temporal.md)).
- **Generative (description as source):** the source is a task description and an ecosystem, and
  the target is a whole name: `P(name | description, ecosystem)`. Trained on names that LLMs invent
  for common tasks, it lists likely hallucinated packages ("slopsquatting"). It also produces
  brand-adjacent names from a protected brand's vocabulary ([coverage.md](coverage.md#new-channels)).

**Kind tokens.** A kind token's embedding is the sum of a learned per-id embedding and embeddings
of its row's features (channel, level, op, roles, expert). The decoder scores kinds by a dot
product with these embeddings, not through a fixed-size output layer. A new row therefore changes
no tensor shape: its token starts from its features, so it is routed and sampled sensibly at once,
and its own embedding is learned at the next training run on its pairs. A row with no pairs stays
`experimental` ([decisions](decisions.md) #31).

## Lexical experts (L3)

Leaf edits that depend on a keyboard, a language, a script or another channel resource are
delegated to small **expert editors**. Each resource-dependent channel in the
[coverage model](coverage.md#new-channels) has one, trained from its teachers and simulators; the
other channels (structure slip, machine, recall, encoding, LLM hallucination, adversarial) run on the class editor.
Each expert has the same encoder–decoder shape and both directions. It is **one shared model per
channel, conditioned on its resource**: a keyboard or touch expert reads the layout's key geometry
as input features, and a language or script expert reads a resource embedding. Its weight keys are
per resource:

| Expert | Weights | Kinds |
|---|---|---|
| keyboard | `models/algo/keyboard/<layout>` | slips: substitute, insert, double-replace; experimental layer miss, dead key, layout confusion and the shortcut chord kinds; over `(key, layer)` pairs, weighted by priors from known typos; see [keyboard.md](keyboard.md) |
| touch | `models/algo/touch/<layout>` | touch-screen and swipe slips, autocorrect replacements |
| voice | `models/algo/voice/<lang>` | dictation and mis-hearing (speech-to-text confusions) |
| ocr | `models/algo/ocr/<script>` | mis-reading (`rn` ↔ `m`, `cl` ↔ `d`) under many fonts |
| translit | `models/algo/translit/<from>-<to>` | cross-script romanisation and its variants |
| semantic | `models/algo/semantic/<lang>` | synonyms, antonyms, translations, abbreviations |
| misspelling | `models/algo/misspelling/<lang>` | word misspellings, vowels, plural forms, and the low-weight arbitrary-letter kinds (`edit.letter_*`) |
| phonetic | `models/algo/phonetic/<lang>` | grapheme edits that keep the sound, homophones; cross-language by chaining two languages |
| numeral | `models/algo/numeral/<lang>` | numbers as words, digits, ordinals (constrained) |
| visual | `models/algo/visual/<script>` | homoglyphs, over a glyph-image encoder |

The class editor's kind token **routes** each leaf edit to an expert, as in a mixture of experts:
`keyboard.substitute` goes to `keyboard/<layout>`, and `phonetic.homophone` goes to
`phonetic/<lang>`. `(expert, lang | layout | script)` resolves to the channel's shared model plus
that resource's adapter, if one has been trained; with no adapter it is the shared model alone,
which is the `_multi` fallback, so coverage degrades gracefully. A new layout is a geometry table
that the shared keyboard expert reads at once; an adapter is trained only where its coverage cells
show the shared model is weak ([decisions](decisions.md) #30).

The kinds, and which expert or level each uses, are listed per algorithm in
[algorithms/](algorithms/README.md).

## How the old names map

Earlier drafts named five architectures. Each is now a named instance:

| Name used in the docs | What it is |
|---|---|
| confusability encoder | trunk + confusability head |
| edit-op tagger | trunk + alignment head |
| tokenizer / part-of-string tagger | trunk + parse heads |
| intent classifier head | trunk + intent head |
| char seq2seq, class seq2seq | editor, leaf level |
| structure model | editor, structure level |
| char LM, affix LM | editor in language-model mode |
| sequence model | editor with a history source |

## The intent classifier head

The intent head scores `P(intentional | variant, target, context)`, which is the main lever against
false positives. It separates an accidental human slip (a fat-finger, a misspelling, a mis-hearing)
from an intentional construction (a homoglyph, a combosquat, a `-js` or `-cli` affix, a graft under
another domain). Its strongest features come from the unified model: the kind of the edit, its level
(structure or leaf), and the **role** of the part it changed. An edit inside a `CORE` leaf at
distance 1 leans accidental; an inserted `KEYWORD` or `AFFIX_ECO` leans intentional. Each kind
declares an intent prior, which the head can override from context. It trains with mined
accidental pairs as negatives and known squats as positives.

## Context conditioning

`Context` enters every network as a prefix token on the encoder side. A name is judged in context:
the same string can be innocent in one project and a squat in another. It carries:

- **class**: the class token that conditions its family's shared trunk and editor;
- **ecosystem / registry**: npm, PyPI, crates, and the registry's rules;
- **target embedding**: the protected name a candidate may be imitating;
- **co-occurring names**: what else is declared alongside it;
- **language / script**: the writing system and language in play;
- **input surface**: keyboard layout, device (physical or touch), OS and program, where known; these
  select keyboard priors and, for shortcuts, the program's keymap ([keyboard.md](keyboard.md));
- **requested kind and direction**, on the generate path;
- **structure**: the name tree's role sequence;
- **patterns**: the pattern-library entries whose correct side matches the name's fragments, with
  their counts and rank;
- **facts**: lexicon facts for the matched tokens, such as a suffix's cost and abuse rate, or a
  package's age and download gap ([lexicon.md](lexicon.md)).

Context is an input, never a hard switch.

## Backends and the ModelStore

Training and inference run on **`burn` 0.22.x**. On CPU the backend is **`burn-flex`**; GPUs go
through **CubeCL (wgpu / cuda)**, with Fusion on by default. A GPU is optional; the default build
targets batched, multithreaded CPU inference. The training loop is generic over the two
architectures, behind the `train` feature. Constrained decoding (trie masks over the logits) is one
shared decoding routine in `nn`, used by every editor.

A **`ModelStore`** serves the weights:

- **embedded defaults** compiled in with `include_bytes!` from `rust/models/`, for the default
  scenario's models only;
- **memory-mapped files** for everything else, loaded lazily on a class's or resource's first use;
- **disk or DB overrides** layered on top, so a promoted bundle replaces a default without a
  rebuild.

Each weight file carries a **`ModelId = (layer, name, resource?, class?, version)`**, where the
resource is a layout, language, script or language pair, and the hash of its training data. A
shared model and each of its adapters are separate weight files. A **detection bundle** freezes
the scenario's family models and their adapters, the experts it routes to, the kind catalogue
snapshot, the ANN index over the protected names' embeddings and the exact-key maps beside it,
the identity facts its confirm queries read and the hallucination set, the pattern snapshot, tries
(vocabularies and the protected names) and thresholds for one scenario, so a pinned bundle
generates and detects deterministically.

## See also

- [tokenizer.md](tokenizer.md): the name tree, part-of-string roles and tag permutations.
- [algorithms/](algorithms/README.md): one page per teacher algorithm, as a kind of edit.
- [kernel.md](kernel.md): how a request compiles to a plan that runs these networks.
- [detection.md](detection.md): correct-then-match.
- [data.md](data.md): what the networks learn from.
