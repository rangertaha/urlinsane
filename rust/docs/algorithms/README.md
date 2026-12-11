# Algorithms with neural networks

The Go version ships 32 hand-written variant algorithms. In urlinsane-rs none of them survives as
code. Each one becomes an **edit kind**: a labelled type of variant that the networks learn to
**generate**. The Go algorithm is the **teacher** for that kind. Its output, exported by the L0
`datasets corpus` command to `rust/corpus/<algo>/<key>/<class>.jsonl`, is training data and nothing
more.

**The rule: the networks generate everything, in both directions.**

- **Typo direction:** from a name, sample its likely variants (permutations of typos).
- **Correction direction:** from an observed name, sample what it was probably meant to be.

No algorithm is a hand-written enumerator in the request path. Closed lists such as domain suffixes
or bit positions survive only as **constraints** on what a network may output, and as a test oracle.

These 32 are the **seed** of a much larger kind catalogue. The Rust plan adds channels (touch,
voice, OCR, transliteration, semantic, LLM hallucination), identity-level and generative kinds, and
many more classes, all as data. See [coverage.md](../coverage.md).

This folder has one page per algorithm. Each page explains how the Rust engine generates that kind
in both directions, and how detection uses it.

![Algorithm families and their networks](../diagrams/algorithms.svg)

## Three levels: identity, structure and leaves

Every name is first tokenized, tagged and parsed into a **name tree** by the class tokenizer (see
[tokenizer.md](../tokenizer.md)): `python-dateutil-cli` becomes `AFFIX_ECO(python)` ·
`CORE(date util)` · `AFFIX_ROLE(cli)`.

![The name tree](../diagrams/name-tree.svg)

The editor works at three levels ([networks.md](../networks.md#architecture-2-the-editor)), in
this order:

1. **Identity.** The editor changes an entity field (registry, mirror, owner, scope, ref, link,
   maintainer) and keeps the string. None of the 32 teacher algorithms is identity-level; those
   kinds (`identity.*`) are listed in [coverage.md](../coverage.md#new-levels-identity-and-generative).
2. **Structure.** The class editor, at **structure level**, permutes the tag tree: it swaps siblings,
   substitutes a token with another of the same role, inserts or deletes a role, and re-attaches a
   subtree. Each sample is a structure template.
3. **Leaves.** The lexical kinds edit the leaves of each template: slips, misspellings, sounds,
   lookalikes and numerals.

Every kind on these pages is therefore one of two things: a **structure operation** on the tag
tree, or a **leaf edit** on a token with a known role. Combined variants such as
`python-dateuti1-cli` (an inserted affix plus a lookalike in the core) come from composing the two.
The kinds on these pages always change the string. Where one of them and an identity or generative
kind describe the same attack, the page says which owns what.

| Level | Operation on the tree | Kinds |
|---|---|---|
| Structure | swap siblings | [tos](tos.md) |
| Structure | same-role substitution | [tld](tld.md), [sld](sld.md), [cns](cns.md), [ons](ons.md) (the structure level picks the `NUM`/`NUMWORD` leaf; the `numeral/<lang>` expert rewrites it through its trie) |
| Structure | insert a role | [afx](afx.md), [cb](cb.md), [si](si.md) |
| Structure | delete or re-attach a subtree | [nsc](nsc.md), [tli](tli.md), [fsd](fsd.md) |
| Structure | relabel an edge separator, split or merge labels | [sep](sep.md), [hi](hi.md), [ho](ho.md), [dhs](dhs.md), [di](di.md), [do](do.md) |
| Leaf | edit characters inside a token | keyboard, character edit, orthography and sound, visual |
| Identity | change an entity field, keep the string | none of the 32 ([coverage.md](../coverage.md#new-levels-identity-and-generative)) |

## Two directions, one model

Every generating network (each L3 lexical expert and each L4 class editor) takes a **direction
token** and is trained on both directions from the same pairs.

| Direction | Distribution | Used by | Output |
|---|---|---|---|
| `typo` | `P(variant \| name, kind, context)` | `generate`, `predict`, the forward check in `detect` | N sampled variants of a name, each with its kind and log-prob |
| `correct` | `P(kind, intended \| observed, context)` | `detect`, `correct`, `explain` | N likely intended names, each with the kind that explains the edit and a log-prob |

The training data serves both directions for free:

- Each teacher pair `name → variant` (`google → goofle`) is a typo example, and flipped it is a
  correction example.
- Each observed human pair (`typo → fix`, mined from public corpora) is a correction example
  natively, and flipped it is a typo example.

The correction decoder emits the **kind token first**, then the intended name. So correcting a name
also says which kind of variant it is, and no separate kind classifier is needed.

## Two decoding modes

| Mode | How the network decodes | Kinds |
|---|---|---|
| **Open** | Free character-level sampling (beam or nucleus), masked only by the class charset. | Human slips, misspellings, sounds, lookalikes, separators, token order: 21 algorithms, 23 kinds. |
| **Constrained** | The varying slot is decoded through a **trie of a closed vocabulary**: suffixes, second-level labels, delegating providers, subdomain labels, affixes, combo keywords, namespace conventions, numeral words, one-bit neighbours. The network still generates, and its probabilities rank the vocabulary; it cannot emit an entry that is not in the list. | `bf`, `cns`, `ons`, `afx`, `cb`, `nsc`, `tld`, `sld`, `si`, `tli`, `fsd`: 11 algorithms, 11 kinds. |

Constrained decoding is how the network learns *which* entries of a list people and attackers really
use, without having to learn the list itself. The full list is still available two ways:

- **`exhaustive` option.** A data operator walks the whole vocabulary and the network scores every
  entry, for callers who want completeness over ranking (pre-registration sweeps).
- **Test oracle.** In evaluation, the network's top N must cover the known-positive entries of the
  enumerated set. A miss is a recall bug.

## Correction is how detection works

Detection is correct-then-match (see [detection.md](../detection.md)):

1. **Correct to known.** Beam-search the correction direction, with the intended name constrained to
   a **trie of the protected names** of that registry. Each hit is `(target, kind, log-prob)`, and
   only real protected names can come out.
2. **Backstop.** ANN retrieval over the confusability embedding, plus the exact structural keys
   (separator skeleton, token bag, numerals to digits, affix strip, label sequence, one-bit
   neighbour, confusable skeleton, core under any suffix, the `(org, pkg)` key), adds targets the
   beam missed.
3. **Forward check.** For each candidate target, the typo direction scores
   `P(dependency | target, kind, context)`. A pair both directions agree on is strong evidence.
4. **Intent and metadata.** The intent head and registry signals turn that into a risk score.

The finding reads as: `reqeusts` is a likely typo of `requests`, kind `edit.transpose`, correction
log-prob −0.07, forward log-prob −1.9, pattern `ue → eu`. Each page's evidence cites the matching
entry of the [pattern library](../networks.md#the-core-types) when one exists.

An **open correction** (no trie) is also available. It serves generic spelling correction through
the MCP `correct` tool, and finds intended names missing from the protected set.

## Families

| Family | Generating network | Keyed by | Algorithms |
|---|---|---|---|
| **Keyboard** | `keyboard/<layout>` expert, both directions, over `(key, layer)` pairs on every modifier layer, weighted by priors from known typos ([keyboard.md](../keyboard.md)); the same expert scores shortcut chords ([shortcuts](../keyboard.md#shortcuts-chord-typos-and-suggestions)) | layout, `_multi` fallback | [acs](acs.md) · [aci](aci.md) · [rar](rar.md) |
| **Character edit** | class editor, leaf level; `bf` constrained to one-bit neighbours | class | [co](co.md) · [cr](cr.md) · [cs](cs.md) · [bf](bf.md) |
| **Orthography & sound** | `misspelling/<lang>`, `phonetic/<lang>`; `numeral/<lang>` constrained to numeral words | language, `_multi` fallback | [cm](cm.md) · [vs](vs.md) · [gr](gr.md) · [gi](gi.md) · [hs](hs.md) · [xhs](xhs.md) · [sp](sp.md) · [cns](cns.md) · [ons](ons.md) |
| **Visual** | `visual/<script>`: substitution model over a glyph-image encoder | script, `_multi` fallback | [hr](hr.md) |
| **Token structure** | trunk parse heads (gaps) + class editor, structure level | class | [di](di.md) · [do](do.md) · [dhs](dhs.md) · [hi](hi.md) · [ho](ho.md) · [sep](sep.md) · [tos](tos.md) |
| **Namespace & affix** | class editor, structure level, slots constrained to the class's affix, keyword and scope tries | class, registry | [afx](afx.md) · [cb](cb.md) · [nsc](nsc.md) |
| **Domain structure** | `Domain` editor, structure level, slots constrained to PSL suffix, label and provider tries | class `Domain` | [tld](tld.md) · [sld](sld.md) · [si](si.md) · [tli](tli.md) · [fsd](fsd.md) |

## All kinds

32 algorithms give 34 kinds, because `gr` and `gi` each split in two (see below). This table is an
excerpt of those 34 seed rows of the kind catalogue, with some fields only;
[coverage.md](../coverage.md#the-kind-catalogue) shows a full row.

| Id | Title | Rust kind | Mode | Intent prior | Level | Expert |
|---|---|---|---|---|---|---|
| [acs](acs.md) | Adjacent Character Substitution | `keyboard.substitute` | Open | accidental | leaf | `keyboard` |
| [aci](aci.md) | Adjacent Character Insertion | `keyboard.insert` | Open | accidental | leaf | `keyboard` |
| [rar](rar.md) | Repetition Adjacent Replacement | `keyboard.double_replace` | Open | accidental | leaf | `keyboard` |
| [co](co.md) | Character Omission | `edit.omit` | Open | accidental | leaf | — |
| [cr](cr.md) | Character Repetition | `edit.repeat` | Open | accidental | leaf | — |
| [cs](cs.md) | Character Swapping | `edit.transpose` | Open | accidental | leaf | — |
| [bf](bf.md) | Bit Flipping | `edit.bitflip` | Constrained | machine (neither) | leaf | — |
| [cm](cm.md) | Common Misspellings | `misspelling.word` | Open | accidental | leaf | `misspelling` |
| [vs](vs.md) | Vowel Swapping | `misspelling.vowel` | Open | accidental | leaf | `misspelling` |
| [gr](gr.md) | Grapheme Replacement | `phonetic.grapheme_replace` · `edit.letter_replace` | Open | accidental · mixed | leaf | `phonetic` · `misspelling` |
| [gi](gi.md) | Grapheme Insertion | `phonetic.grapheme_insert` · `edit.letter_insert` | Open | accidental · mixed | leaf | `phonetic` · `misspelling` |
| [hs](hs.md) | Homophone Substitution | `phonetic.homophone` | Open | accidental-leaning | leaf | `phonetic` |
| [xhs](xhs.md) | Cross-language Homophone | `phonetic.cross_language` | Open | accidental-leaning | leaf | `phonetic` (chained) |
| [sp](sp.md) | Singular Pluralise | `misspelling.number` | Open | mixed | leaf | `misspelling` |
| [cns](cns.md) | Cardinal Substitution | `numeral.cardinal` | Constrained | intentional-leaning | structure, leaf | `numeral` |
| [ons](ons.md) | Ordinal Substitution | `numeral.ordinal` | Constrained | intentional-leaning | structure, leaf | `numeral` |
| [hr](hr.md) | Homoglyph Replacement | `visual.homoglyph` | Open | intentional | leaf | `visual` |
| [di](di.md) | Dot Insertion | `structure.dot_insert` | Open | mixed | structure | — |
| [do](do.md) | Dot Omission | `structure.dot_omit` | Open | accidental-leaning | structure | — |
| [dhs](dhs.md) | Dot Hyphen Substitution | `structure.dot_hyphen` | Open | intentional-leaning | structure | — |
| [hi](hi.md) | Hyphen Insertion | `structure.hyphen_insert` | Open | intentional-leaning | structure | — |
| [ho](ho.md) | Hyphen Omission | `structure.hyphen_omit` | Open | accidental-leaning | structure | — |
| [sep](sep.md) | Separator Substitution | `structure.separator` | Open | intentional-leaning | structure | — |
| [tos](tos.md) | Token Order Swap | `structure.token_order` | Open | mixed | structure | — |
| [afx](afx.md) | Affix Squatting | `namespace.affix` | Constrained | intentional | structure | — |
| [cb](cb.md) | Combo Squatting | `namespace.combo` | Constrained | intentional | structure | — |
| [nsc](nsc.md) | Namespace Confusion | `namespace.scope` | Constrained | intentional | structure | — |
| [tld](tld.md) | Wrong TLD | `domain.suffix_swap` | Constrained | intentional | structure | — |
| [sld](sld.md) | Wrong Second-Level Domain | `domain.sld_swap` | Constrained | intentional | structure | — |
| [si](si.md) | Subdomain Insertion | `domain.subdomain_insert` | Constrained | intentional | structure | — |
| [tli](tli.md) | TLD Insertion | `domain.level_squat` | Constrained | intentional | structure | — |
| [fsd](fsd.md) | Delegated Subdomain | `domain.delegated` | Constrained | intentional | structure | — |

Each row is a seed row of the [kind catalogue](../coverage.md#the-kind-catalogue). **Expert** is the
row's `expert` field (`—` means the class editor generates the edit itself). A Constrained row has a
`constraint_query` (its trie at `models/class/<class>/vocab/<kind>`), except `bf`, whose one-bit mask
is built from the class charset. No row has an `identity_field`. The channel follows the family:
keyboard (with `co`, `cr`, `cs`), spelling and sound, numeral (`cns`, `ons`), visual, machine
(`bf`), and structure slip (the token-structure kinds). The namespace and domain kinds belong to the
adversarial channel ([coverage.md](../coverage.md#new-channels)).

An intent prior is only a feature. The learned intent head can override it from context (see
[networks.md](../networks.md#the-intent-classifier-head)).

## Decisions

These were settled on 2026-12-11.

- **gr and gi are two kinds each.** `phonetic.grapheme_replace` / `phonetic.grapheme_insert` are
  edits that keep the sound (`ph`→`f`, a silent letter), generated by `phonetic/<lang>`.
  `edit.letter_replace` / `edit.letter_insert` are any letter of the alphabet at any position, the
  teacher's full output, generated by the `misspelling/<lang>` expert at low weight (the class
  editor's kind token routes these leaf edits to it, as for every leaf kind). The teacher's pairs are
  split between them by a phonetic round-trip check.
- **Whole-host data comes from the Go exporter.** `datasets corpus` gains an additive
  `--whole-host` mode that varies the full host, subdomain labels included, so cases like
  `wwwexample.com` and `login-example.com` have teacher data. The Go CLI, its output, hashes and
  stores do not change. See [data.md](../data.md#the-go-teacher).
- **Missing language data is added under `datasets/`,** additively, shared by Go and Rust, with each
  source's licence checked before import:
  - `datasets/phonetics/homophone` gains a per-spelling language (and IPA) tag, for [xhs](xhs.md).
  - `datasets/languages/<lang>/ordinal.lst`: ordinal suffixes and words per language, for
    [ons](ons.md).
  - `datasets/languages/<lang>/inflection.lst`: singular/plural pairs per language (UniMorph,
    Wiktionary), for [sp](sp.md).
- **cb and afx apply to every class,** each class with its own learned vocabulary: `-login`,
  `-secure`, `-support` for `Domain`; `-js`, `py-`, `-cli` for `Package`; `real`, `_official`,
  `the` for `Username`.

## Corpus paths

The teacher corpus lives at `rust/corpus/<algo>/<key>/<class>.jsonl`, where `<key>` is:

- a **layout** id for the keyboard kinds (`acs`, `aci`, `rar`);
- a **language** code for kinds the teacher runs per language (`cm`, `vs`, `gr`, `gi`, `hs`, `hr`,
  `cns`, `ons`, `cb`), and `en` for `sp`, whose teacher applies English rules to every name;
- `_multi` for `xhs`, whose groups cross languages by construction;
- `_any` for kinds that use neither (`co`, `cr`, `cs`, `bf`, the token-structure kinds, `afx`,
  `nsc` and the domain kinds). The input list's language still travels in each row's `language`
  field.

Rows from the whole-host mode add `"scope": "host"`; the default is `"scope": "label"`.

## Where each piece lives

Every piece is part of the two architectures in [networks.md](../networks.md); nothing here is a
separate model type. The paths are stable keys, not separate models ([decisions](../decisions.md)
#30): `models/class/<class>/trunk` and `…/editor` resolve to the class family's shared model plus
the class adapter, if one is trained, and `models/algo/<expert>/<resource>` to the channel's shared
model plus the resource adapter, if one is trained.

| Piece | Weights / data | What it is | Used by |
|---|---|---|---|
| tokenizer, part-of-string tagger, parser | `models/class/<class>/trunk` | the trunk's parse heads | every kind ([tokenizer.md](../tokenizer.md)) |
| class seq2seq | `models/class/<class>/editor` | the editor, leaf level | character-edit, letter, constrained kinds |
| structure model | `models/class/<class>/editor` | the editor, structure level | every structure-level kind |
| affix LM | `models/class/<class>/editor` | the editor in language-model mode, over tokens | builds the vocabulary for [afx](afx.md), [cb](cb.md) |
| lexical experts | `models/algo/<expert>/<lang \| layout \| script>` | small editors, routed by kind | keyboard, orthography and sound, visual |
| keyboard priors | a `keyboard_prior` record per layout and family, with the keyboard expert's model card | slip weights over `(key, layer)` pairs, learned from known typos ([keyboard.md](../keyboard.md#weighting-slips-from-known-typos)) | the keyboard kinds |
| pattern library | `pattern` records in L1, per level and scope ([data.md](../data.md#schema--tables-and-relations)) | recurring correct → incorrect fragments mined from aligned pairs | rules, features and evidence for every kind |
| constraint tries | `models/class/<class>/vocab/<kind>` | queries over the [lexicon](../lexicon.md): PSL, labels, providers, affixes, keywords, numerals | every Constrained kind |
| protected-name trie | per scenario and registry, built at bundle time | the protected set | `correct` to known (detect) |

The vocabularies and the protected-name trie are frozen into a detection bundle, so a pinned bundle
generates and detects deterministically.

## Cross-cutting rules

- **Skeletons are separate.** Canonicalisation keeps a name's original characters and stores its
  confusable skeleton in a separate field. See [hr](hr.md) and [detection.md](../detection.md).
- **Registry identity filters variants.** A variant that canonicalises to the target's own
  registry identity is not a distinct name (for example PyPI `my_lib` and `my-lib`). Generate
  drops it and detect never raises it. See [sep](sep.md).
- **Backstops, not generators.** The exact structural keys (separator skeleton, token bag,
  numerals to digits, affix strip, label sequence, one-bit neighbour, confusable skeleton, core
  under any suffix, the `(org, pkg)` key) are deterministic lookups on
  the detect path only. They catch what the correction beam misses; they never generate.
- **"Machine" intent** ([bf](bf.md)) is a prior feature for the intent head, not a third output.

## Open questions

Each page lists its own. These cut across several pages:

- **Overlapping kinds.** `example.com.br` is both [tld](tld.md) and [tli](tli.md). Correction emits
  both kind tokens with their probabilities; whether generate keeps one is open.
- **Overlaps with the new kinds.** The rule is that a kind here owns any change to the string, and an
  `identity.*` kind owns a change to the entity with the string kept: [nsc](nsc.md) versus
  `identity.scope` and `identity.registry`; [tld](tld.md), [sld](sld.md), [fsd](fsd.md) versus
  `identity.mirror` and `identity.expired_domain`. A brand-adjacent generative name that is one
  inserted affix or keyword away from a protected name is [afx](afx.md) or [cb](cb.md); the
  generative kind owns names with no single protected source. A string channel that overlaps a
  teacher kind (touch and [acs](acs.md), voice and [hs](hs.md), OCR and [hr](hr.md)) is a separate
  row; correction emits both kind tokens.
- **Beam width versus recall.** Trie-constrained correction is exact only within the beam. The width
  per class, and how often the backstop finds what the beam missed, are measured, not assumed.
- **Per-suffix and affix facts** (cost, registration openness, abuse rate) feed `Context` for the
  domain and namespace kinds and belong in the [data.md](../data.md) schema.

## Page template

Every page has the same sections:

1. **Summary.** Family, mode, Rust kind, intent prior, the classes it applies to, and the network
   (level and expert): the fields of the kind's [catalogue](../coverage.md#the-kind-catalogue) row.
2. **What it captures.** The variant shape, with examples, and why it fools people.
3. **Walkthrough.** The Go teacher's own test case (`internal/plugins/variant/<id>/<id>_test.go`,
   `TestGeneratesKnownVariants`): its input and expected outputs, quoted exactly. Then the same
   input, and one realistic name, followed through the Rust pipeline: parse into a name tree, the
   typo direction, the correction direction, and detection. Probabilities in walkthroughs are
   illustrative, and say so.
4. **The network.** Which L3/L4 network generates it, in the typo and correction directions; input
   and output shapes; any constraint trie; where `Context` enters; how `(algo, lang | layout)`
   resolves.
5. **Lexicon.** The [lexicon](../lexicon.md) roles the kind reads (gazetteer features, its
   constraint trie as a query, existence checks, facts) and what it adds back.
6. **Training data.** The L0 teacher corpus, L0b observed pairs, how each feeds both directions,
   negatives, and weighting.
7. **In the DAG.** The operators on the generate path and on the detect path. Neural operators are
   marked **NN**, data operators **D**.
8. **Detection.** How correction recovers the target and kind, the backstop for this kind, and the
   evidence attached, including the matching pattern.
9. **Evaluation.** Metrics for both directions and the gold-set cases.
10. **Limits and open questions.**

## See also

- [networks.md](../networks.md): the two architectures (encoder, editor) and the lexical experts these pages instance.
- [kernel.md](../kernel.md): how the operators named here compose into a hybrid ANN+DAG plan.
- [data.md](../data.md): the teacher corpus and observed pairs.
- [detection.md](../detection.md): how correction, kind and intent become a finding.
