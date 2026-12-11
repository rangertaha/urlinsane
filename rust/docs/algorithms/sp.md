# sp — Singular Pluralise

## Summary

- **Family:** Orthography & sound.
- **Mode:** Open.
- **Rust kind:** `misspelling.number`.
- **Intent prior:** mixed.
- **Classes:** `Package` and `Repository` first (where singular/plural siblings are common and
  dangerous), then `Domain`, `ContainerImage`, `Username`, and brand and organisation names (class `Unclassed`).
- **Network:** lexical expert `misspelling/<lang>`, leaf level, both directions, `_multi`
  fallback.
## What it captures

A word in the name switched between singular and plural: `request` ↔ `requests`, `util` ↔ `utils`,
`color` ↔ `colors`, `type` ↔ `types`, `example` → `examples`, `child` → `children`, `analysis` →
`analyses`, German `Buch` → `Bücher`, French `cheval` → `chevaux`. A user who remembers the name's
meaning but not its exact form types the other number; a reader sees the word they expect.

**Intent is genuinely mixed.** In package registries a singular/plural pair is often two legitimate,
unrelated projects (npm `request` and `requests`, many `util` / `utils`). It is also one of the
oldest squat shapes, because the sibling looks so natural. Generation is easy; telling the legit
sibling from the squat is the hard part, so this page puts its weight on hard negatives and context.

The Go teacher (`internal/plugins/variant/sp`) runs the whole name through an English inflection
rule set (`pkg/nlp`) and emits the other number. It applies English rules to every name regardless
of language, inflects only the whole token (not a word inside `python-dateutil`), and knows no other
language's morphology.

## Walkthrough

**Go test case.** From `internal/plugins/variant/sp/sp_test.go`:

```go
// the name pluralised, or a plural made singular.
func TestGeneratesKnownVariants(t *testing.T) {
	got := sp.Spec().Gen("example")
	want := []string{"examples"}
	...
```

`sp.Spec()` takes no language: Go applies its English inflection rules to any name. The check is a
subset (`varianttest.Missing`). The other tests state rules Rust keeps: never return the input, no
duplicates, empty input gives nothing.

**Parse.** The test input, and a realistic `Package` (PyPI):

```
example                  python-dateutil
NAME                     NAME (Package)
└─ CORE                  └─ CORE_PHRASE
   └─ WORD  example         ├─ AFFIX_ECO  python   ─attaches_to(-)→ CORE
                            └─ CORE
                               ├─ WORD  date
                               └─ WORD  util     ─compound(none)→ date
```

**Typo direction.** The number classifier calls `example` singular and countable, and `examples` is
the training target from the Go pair. For the realistic name, the structure model selects the last
`WORD` leaf of `CORE` (illustrative):

```
<typo> <misspelling.number> util  →  utils  −0.2     (python-dateutils)
<typo> <misspelling.number> date  →  dates  −2.7     (python-datesutil, rarely chosen)
```

The teacher inflects only the whole token `python-dateutil`; the leaf edit inflects the word that
people actually change.

**Correction direction.** `<correct> examples` → `<misspelling.number> example`, undoing the Go
`want`. On detect, `python-dateutils` decodes through the protected-name trie to
`<misspelling.number> python-dateutil`.

**Detect** (illustrative):

```
candidate  python-dateutils
target     python-dateutil
kind       misspelling.number
tree diff  edit leaf WORD "util": singular → plural "+s"
log-prob   correct −0.2 · forward −0.2
intent     0.7 (mixed prior; new maintainer, published last week, target has 10⁸ downloads)
```

## The network

A leaf-level edit of the class editor, routed by `<misspelling.number>` to the `misspelling/<lang>`
lexical expert of [cm](cm.md). Number inflection is orthographic
morphology in one language, the same level as [cm](cm.md) and [vs](vs.md).

The span is one `WORD` or `CORE` leaf from the [tokenizer](../tokenizer.md). Inflecting the last
content word of a compound is the common case (`python-dateutil` → `python-dateutils`), and in an
unseparated name (`pythondateutil`) the tagger supplies the word boundary.

- **Typo direction** (`<typo>`, `<misspelling.number>`): word span `[B, L]` (L ≤ 64) + `Context` → N
  rewrites in the other number with log-probs `[B, N]`, default N = 4 (most words have one or two
  other forms; doublets like `indexes` / `indices` add a third).
- **Correction direction** (`<correct>`): observed span → kind token, then the intended span.
  `colours` against protected `colour` gives `<misspelling.number> colour`.
- **Auxiliary head:** a per-span number classifier `[B, 3]` (singular, plural, uncountable) on the
  encoder output; uncountables (`news`, `mail`, `media`) produce nothing in the typo direction.
- **Context fields that matter:** `language` (picks the morphology), `ecosystem` (plural package
  names are a convention in some registries, such as `*-utils` on npm, and not in others).

`(misspelling, lang)` resolves to `models/algo/misspelling/<lang>` or
`models/algo/misspelling/_multi`.

## Lexicon

What this kind reads from and adds to the [lexicon](../lexicon.md), always through the class's
view ([scoped by class](../lexicon.md#scoped-by-class)):

- **Gazetteer roles read:** `WORD` per language, and the `inflection` relation between singular and plural `WORD` entries; `CORE`.
- **Slot:** Open; the `misspelling/<lang>` expert generates.
- **Existence check:** against the class's existence role ([existence by class](../lexicon.md#existence-by-class)); a correction to a name that does not exist is discarded.
- **Facts used:** Whether both forms exist as `PACKAGE` entries, since sibling packages like `request`/`requests` are common.
- **Adds back:** Nothing new; existence results update the facts of the two forms.

## Training data

- **Inflection lists (new data):** under the dataset decision, each language gains
  `datasets/languages/<lang>/inflection.lst`, singular/plural pairs built from UniMorph and
  Wiktionary inflection tables. The file is additive: Go's `sp` keeps its rule set and output, and
  can read the list later. Licences are checked before import (UniMorph's licence varies by
  language; Wiktionary is CC BY-SA). Each pair is a typo example in both orders and, flipped, a
  correction example. Weight 1.0. This is what gives non-English languages a model at all.
- **L0 teacher:** `rust/corpus/sp/en/<class>.jsonl`. English only, weight 0.5, both directions. Its
  output for non-English names is not used as positives.
- **L0b observed:** mined `typo → fix` pairs whose edit is a number change. Rare in typo corpora;
  mainly a check.
- **Hard negatives (the important set):** registry pairs where both forms exist, both are old, both
  have independent maintainers and substantial downloads, mined from the L1 `package` table. They
  train the **intent head** as non-intentional, with registry metadata in `Context`. Known
  number-shaped squats from advisories and takedown lists are its positives.

## In the DAG

Generate path: **D** canonicalise → **D** split → **NN** tokenize and tag → **NN** structure permute
(tag tree; selects the `WORD` leaves to edit) → **NN** `misspelling/<lang>` number classifier →
**NN** `<typo>` `<misspelling.number>` on countable leaves → **D** reassemble → **D** merge → **D** dedupe, registry-identity filter → **D** existence check ([lexicon](../lexicon.md): registered or unregistered) → **NN** intent head → **D** emit.

Detect path: **D** canonicalise → **D** split → **NN** tokenize and tag → **NN**
`misspelling/<lang>`, `<correct>`, beam over the protected-name trie → **NN** backstop (ANN
retrieval) → **NN** forward check, `<typo>` `<misspelling.number>` → **D** registry metadata join
(age, maintainers, downloads of both names) → **D** tree diff → **NN** intent head → **D** score / merge → **D**
apply-policy → **D** emit.

## Detection

The correction beam turns `python-dateutils` into `(python-dateutil, misspelling.number, log-prob)`,
and the forward check confirms the pair are two numbers of one word. That part is reliable; the
backstop is ANN retrieval; this kind has no exact structural key (the token-bag key does not
match, because the inflected token itself differs).
The finding's weight comes from the **intent head** reading the metadata: a plural published last
week by a new maintainer, with an install script, next to a popular singular, scores high; two
decade-old siblings with separate communities score low and normally fall below policy thresholds.

Evidence: target, the inflected word with its two forms and its token role, number labels,
correction and forward log-probs, the metadata comparison, intent score, language, resolved model
id. The evidence cites the matching [pattern](../networks.md#the-core-types) when one exists (a plural `-s` on the last word, token level).

## Evaluation

- **Typo hit-rate@N** (N = 1, 4) on held-out `inflection.lst` pairs per language.
- **Teacher-variant recovery** on English test names.
- **Correction top-1 / top-5** on held-out inflection pairs (open) and on known number-shaped squats
  against the protected trie.
- **Beam vs backstop recall.**
- **Precision on hard negatives** is the gating metric: the legit-sibling set must not be flagged
  above `low` severity under the default policy.
- Gold-set cases: hard negatives `request` / `requests`, `util` / `utils`, `color` / `colors`;
  positives from known number-shaped package squats in the advisory feeds.

## Limits and open questions

- Which word in a compound to inflect: the last content word is the default, but `types-requests` /
  `type-requests` inflects the first. The structure model's leaf selection learns it from registry
  data; is that enough?
- Languages without number inflection on nouns (ja, zh) produce nothing; that is correct.
- Agglutinative languages (tr, fi, hu) inflect for case and number together. `inflection.lst` keeps
  only number pairs; other suffixes stay out of this kind.
- The legit-sibling set drifts as registries grow; re-mine it at each `db sync`, do not freeze it.

## See also

- [README.md](README.md): the index, directions, modes and dataset decisions.
- [cm](cm.md): the shared `misspelling/<lang>` network.
- [../lexicon.md](../lexicon.md): known tokens per role, existence checks.
- [../tokenizer.md](../tokenizer.md): word leaves and the structure model.
- [../networks.md](../networks.md#the-intent-classifier-head): the intent head this kind leans on.
- [../detection.md](../detection.md): metadata signals and the gold set.
- [../kernel.md](../kernel.md), [../data.md](../data.md).
