# Algorithms with neural networks

The Go version ships 32 hand-written variant algorithms. In urlinsane-rs, none of them survives
as code. Each one becomes an **edit kind**: a labelled shape of variant that the networks learn to
produce, recognise and score. The Go algorithm is the **teacher** for that kind. Its output, exported
by the L0 `datasets corpus` command to `rust/corpus/<algo>/<lang-or-layout>/<class>.jsonl`, is
training data and nothing more.

This folder has one page per algorithm. Each page explains how the Rust engine handles that kind of
variant with ANNs, both forward (generate) and inverse (detect).

![Algorithm families and their networks](../diagrams/algorithms.svg)

## Three modes

Not every kind is a good fit for generation by a network. Each page states which mode it uses.

| Mode | What the network does | When |
|---|---|---|
| **Learned** | A network generates the variants by sampling, with log-probs. The teacher's rules are training data only. | The space is open and shaped by human behaviour: slips, misspellings, sounds, lookalikes. |
| **Hybrid** | A small deterministic **enumerator** (a data operator) proposes a closed candidate set. A network **ranks** it by `P(variant \| target, context)`. | The space is a finite list: suffixes, providers, keywords, bit positions. Enumerating it is exact and cheap; learning to enumerate it would only add error. |
| **Detect-side** | Every kind, in every mode, is recognised on the inverse path. The **edit-op tagger** labels the edit path, and the class model's **kind head** names the edit kind that explains the pair. | Always. |

## The edit-kind head

Detection needs to know *which kind* of variant a candidate is, not only that it is close to a
target. The kind is evidence for a finding, and it feeds the intent head. Each L4 class model
therefore carries a multi-label **kind head** over the edit-op tagger's encoding of the aligned
`(candidate, target)` pair. Its labels are the edit kinds on these pages. It trains on the teacher
corpus, where the label comes free from the file path, and on observed pairs labelled by alignment.

The Rust id of a kind is `<family>.<op>`, for example `keyboard.substitute`. The teacher id (`acs`)
appears only in corpus paths and model cards.

## Families

| Family | Network (L3 / L4) | Keyed by | Kinds |
|---|---|---|---|
| **Keyboard** | `keyboard/<layout>`: a slip model over key geometry | layout, with a `_multi` fallback | [acs](acs.md) · [aci](aci.md) · [rar](rar.md) |
| **Character edit** | L4 class seq2seq + edit-op tagger, layout-free | class | [co](co.md) · [cr](cr.md) · [cs](cs.md) · [bf](bf.md) |
| **Orthography & sound** | `misspelling/<lang>`, `phonetic/<lang>`, `numeral/<lang>` | language, with a `_multi` fallback | [cm](cm.md) · [vs](vs.md) · [gr](gr.md) · [gi](gi.md) · [hs](hs.md) · [xhs](xhs.md) · [sp](sp.md) · [cns](cns.md) · [ons](ons.md) |
| **Visual** | `visual/<script>`: glyph-image encoder | script, with a `_multi` fallback | [hr](hr.md) |
| **Token structure** | L4 segmenter + class seq2seq | class | [di](di.md) · [do](do.md) · [dhs](dhs.md) · [hi](hi.md) · [ho](ho.md) · [sep](sep.md) · [tos](tos.md) |
| **Namespace & affix** | L4 affix/keyword LM (learned from registries) + ranker | class, registry | [afx](afx.md) · [cb](cb.md) · [nsc](nsc.md) |
| **Domain structure** | Domain-class ranker over enumerated suffixes | class `Domain` | [tld](tld.md) · [sld](sld.md) · [si](si.md) · [tli](tli.md) · [fsd](fsd.md) |

## All 32

| Id | Title | Rust kind | Mode | Intent prior |
|---|---|---|---|---|
| [acs](acs.md) | Adjacent Character Substitution | `keyboard.substitute` | Learned | accidental |
| [aci](aci.md) | Adjacent Character Insertion | `keyboard.insert` | Learned | accidental |
| [rar](rar.md) | Repetition Adjacent Replacement | `keyboard.double_replace` | Learned | accidental |
| [co](co.md) | Character Omission | `edit.omit` | Learned | accidental |
| [cr](cr.md) | Character Repetition | `edit.repeat` | Learned | accidental |
| [cs](cs.md) | Character Swapping | `edit.transpose` | Learned | accidental |
| [bf](bf.md) | Bit Flipping | `edit.bitflip` | Hybrid | machine (neither) |
| [cm](cm.md) | Common Misspellings | `misspelling.word` | Learned | accidental |
| [vs](vs.md) | Vowel Swapping | `misspelling.vowel` | Learned | accidental |
| [gr](gr.md) | Grapheme Replacement | `phonetic.grapheme_replace` | Learned | accidental |
| [gi](gi.md) | Grapheme Insertion | `phonetic.grapheme_insert` | Learned | accidental |
| [hs](hs.md) | Homophone Substitution | `phonetic.homophone` | Learned | accidental-leaning |
| [xhs](xhs.md) | Cross-language Homophone | `phonetic.cross_language` | Learned | accidental-leaning |
| [sp](sp.md) | Singular Pluralise | `misspelling.number` | Learned | mixed |
| [cns](cns.md) | Cardinal Substitution | `numeral.cardinal` | Hybrid | intentional-leaning |
| [ons](ons.md) | Ordinal Substitution | `numeral.ordinal` | Hybrid | intentional-leaning |
| [hr](hr.md) | Homoglyph Replacement | `visual.homoglyph` | Learned | intentional |
| [di](di.md) | Dot Insertion | `structure.dot_insert` | Learned | mixed |
| [do](do.md) | Dot Omission | `structure.dot_omit` | Learned | accidental-leaning |
| [dhs](dhs.md) | Dot Hyphen Substitution | `structure.dot_hyphen` | Learned | intentional-leaning |
| [hi](hi.md) | Hyphen Insertion | `structure.hyphen_insert` | Learned | intentional-leaning |
| [ho](ho.md) | Hyphen Omission | `structure.hyphen_omit` | Learned | accidental-leaning |
| [sep](sep.md) | Separator Substitution | `structure.separator` | Learned | intentional-leaning |
| [tos](tos.md) | Token Order Swap | `structure.token_order` | Learned | mixed |
| [afx](afx.md) | Affix Squatting | `namespace.affix` | Hybrid | intentional |
| [cb](cb.md) | Combo Squatting | `namespace.combo` | Hybrid | intentional |
| [nsc](nsc.md) | Namespace Confusion | `namespace.scope` | Hybrid | intentional |
| [tld](tld.md) | Wrong TLD | `domain.suffix_swap` | Hybrid | intentional |
| [sld](sld.md) | Wrong Second-Level Domain | `domain.sld_swap` | Hybrid | intentional |
| [si](si.md) | Subdomain Insertion | `domain.subdomain_insert` | Hybrid | intentional |
| [tli](tli.md) | TLD Insertion | `domain.level_squat` | Hybrid | intentional |
| [fsd](fsd.md) | Delegated Subdomain | `domain.delegated` | Hybrid | intentional |

An intent prior is only a feature. The learned intent head can override it from context (see
[networks.md](../networks.md#the-intent-classifier-head)).

## Corpus paths

The teacher corpus lives at `rust/corpus/<algo>/<key>/<class>.jsonl`, where `<key>` is:

- a **layout** id for the keyboard kinds (`acs`, `aci`, `rar`);
- a **language** code for kinds the teacher runs per language (`cm`, `vs`, `gr`, `gi`, `hs`, `hr`,
  `cns`, `ons`, `cb`, and `sp`, which is `en` only for now);
- `_multi` for `xhs`, whose groups cross languages by construction;
- `_any` for kinds that use neither (`co`, `cr`, `cs`, `bf`, the token-structure kinds, `afx`,
  `nsc` and the domain kinds). The input list's language still travels in each row's `language`
  field.

## Class heads

The pages add small per-class heads. Each one is an instance of an existing
[architecture](../networks.md), so the set of five does not grow.

| Head | Weights | Built from | Used by |
|---|---|---|---|
| kind head | `models/class/<class>/kind` | edit-op tagger encoder + multi-label head | all kinds (detect) |
| `segmenter` | `models/class/<class>/segmenter` | edit-op tagger, labels per gap | token-structure kinds |
| `permuter` | `models/class/<class>/permuter` | small pointer network over tokens | [tos](tos.md) |
| `ranker` | `models/class/<class>/ranker` | confusability encoder + scoring head | all Hybrid kinds |
| `affix_lm` | `models/class/<class>/affix_lm` | char LM over registry name tokens | [afx](afx.md), [cb](cb.md) |

On the generate path, a network that serves several kinds takes the **requested kind** as a
`Context` input (see [networks.md](../networks.md#context-conditioning)).

## Cross-cutting decisions

- **Skeletons are separate.** Canonicalisation keeps a name's original characters and stores its
  confusable skeleton in a separate field. See [hr](hr.md) and [detection.md](../detection.md).
- **Registry identity filters variants.** A variant that canonicalises to the target's own
  registry identity is not a distinct name (for example PyPI `my_lib` and `my-lib`). Generate
  drops it and detect never raises it. See [sep](sep.md).
- **Exact structural lookups sit beside ANN retrieval.** Some kinds are far from their target in
  embedding space even though they are trivially related: affix strip, token bag, numeral-to-digit,
  label sequence, single bit flip. Detect runs these deterministic lookups next to ANN retrieval,
  so recall does not depend on the encoder for them.
- **"Machine" intent** ([bf](bf.md)) is a prior feature for the intent head, not a third output.

## Open questions from the pages

Each page lists its own. These cut across several pages:

- The teacher varies only the registrable label of a domain, so whole-host cases (`wwwexample.com`,
  `login-example.com`) need either a Rust-side augmentation operator or an additive whole-host mode
  in `datasets corpus`.
- **gr/gi narrowing.** The teacher's grapheme lists are whole alphabets. The pages narrow
  [gr](gr.md) and [gi](gi.md) to sound-preserving edits and treat the remaining teacher pairs as
  negatives. This narrowing still needs sign-off.
- **Missing data.** [xhs](xhs.md) needs a per-spelling language tag on cross-language homophone
  groups, [ons](ons.md) needs a table of ordinal suffixes per language, and [sp](sp.md) needs
  inflection data for languages other than English.
- **Scope of cb and afx.** [cb](cb.md) and [afx](afx.md) are scoped to packages and repositories
  here, while the teacher also applies cb to domains and afx to usernames.
- **Overlapping kinds.** `example.com.br` is both [tld](tld.md) and [tli](tli.md). Detect reports
  both; whether generate keeps one is open.
- **Per-suffix and affix tables.** Their facts tables (cost, registration openness, abuse rate)
  belong in the [data.md](../data.md) schema.

## Page template

Every page has the same sections:

1. **Summary.** Family, mode, Rust kind, intent prior, the classes it applies to.
2. **What it captures.** The variant shape, with examples, and why it fools people.
3. **The network.** Which L3/L4 network produces it, its input and output and their shapes, where
   `Context` enters, and how `(algo, lang | layout)` resolves.
4. **Training data.** The L0 teacher corpus, L0b observed pairs, negatives, and weighting.
5. **In the DAG.** The operators on the generate path and on the detect path. Neural operators are
   marked **NN**, data operators **D**.
6. **Detection.** How the inverse path recognises this kind and the evidence it attaches.
7. **Evaluation.** Metrics and the gold-set cases.
8. **Limits and open questions.**

## See also

- [networks.md](../networks.md): the five L2 architectures these pages instance.
- [kernel.md](../kernel.md): how the operators named here compose into a hybrid ANN+DAG plan.
- [data.md](../data.md): the teacher corpus and observed pairs.
- [detection.md](../detection.md): how kind and intent become a finding.
