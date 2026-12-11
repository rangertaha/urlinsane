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
- **`Entity`**: the name tree plus what the name points at: class, registry, namespace, owner,
  version or ref, links, maintainers, creation time and signals ([coverage.md](coverage.md#new-levels-identity-and-generative)).
- **`Edit`**: one change to an entity:
  `{ level: leaf | structure | identity, op, node_or_field, kind, before, after }`. A generative
  edit has no source and produces a whole new name.
  For example, `{ structure, insert, CORE_PHRASE, namespace.affix, —, AFFIX_ROLE "cli" }`, or
  `{ leaf, transpose, CORE "requests", edit.transpose, "ue", "eu" }`.
- **`Variant`**: a tree, the edit script that produced it from its source, the direction, the
  log-prob, and the evidence.
- **`Context`**: ecosystem and registry, target embedding, co-occurring names, language and script,
  requested kind, and the name tree's role sequence.
- **`Kind`**: a row of the **kind catalogue**, which is data: channel, level, operation, roles,
  intent prior, expert, constraint query, identity field, classes, teachers and status. The
  editor's kind vocabulary is the set of active rows ([coverage.md](coverage.md#the-kind-catalogue)).

## Architecture 1: the encoder

A bidirectional transformer over characters. Each character's input is its char embedding, plus
its leaf **role**, its **path** to the tree root, the separator before it, its **gazetteer
features** (which [lexicon](lexicon.md) roles its span matches), and position. The role and path
come from the parse, so on the parse pass itself only the `split` roles are known. `Context`
is a prefix token. Shape: `[B, L] chars (+ tree features) → [B, L, d]`, with a pooled `[B, d]`.

One **trunk per class** (`models/class/<class>/trunk`) is shared by these heads:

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
(structure level) or characters (leaf level). One editor per class sits at
`models/class/<class>/editor`.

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

## Lexical experts (L3)

Leaf edits that depend on a keyboard, a language, a script or another channel resource are
delegated to small **expert editors**. Each channel in the [coverage model](coverage.md#new-channels)
has one, trained from its teachers and simulators. Each has the same encoder–decoder shape and both directions, and is keyed by its
resource:

| Expert | Weights | Kinds |
|---|---|---|
| keyboard | `models/algo/keyboard/<layout>` | slips: substitute, insert, double-replace |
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
`phonetic/<lang>`. `(expert, lang | layout | script)` resolves to that model or to the shared
`_multi` fallback, so coverage degrades gracefully. A new layout is a geometry table, not a new
model architecture.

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

- **ecosystem / registry**: npm, PyPI, crates, and the registry's rules;
- **target embedding**: the protected name a candidate may be imitating;
- **co-occurring names**: what else is declared alongside it;
- **language / script**: the writing system and language in play;
- **requested kind and direction**, on the generate path;
- **structure**: the name tree's role sequence;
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

- **embedded defaults** compiled in with `include_bytes!` from `rust/models/`;
- **disk or DB overrides** layered on top, so a promoted bundle replaces a default without a
  rebuild.

Each weight file carries a **`ModelId = (layer, name, lang-or-layout?, class?, version)`** and the
hash of its training data. A **detection bundle** freezes the trunk, editor, experts, tries
(vocabularies and the protected names) and thresholds for one scenario, so a pinned bundle
generates and detects deterministically.

## See also

- [tokenizer.md](tokenizer.md): the name tree, part-of-string roles and tag permutations.
- [algorithms/](algorithms/README.md): one page per teacher algorithm, as a kind of edit.
- [kernel.md](kernel.md): how a request compiles to a plan that runs these networks.
- [detection.md](detection.md): correct-then-match.
- [data.md](data.md): what the networks learn from.
