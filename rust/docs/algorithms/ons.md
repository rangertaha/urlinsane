# ons — Ordinal Substitution

## Summary

- **Family:** Orthography & sound.
- **Mode:** Constrained (the numeral slot decodes through the language's ordinal-word / digit trie).
- **Rust kind:** `numeral.ordinal`.
- **Intent prior:** intentional-leaning.
- **Classes:** `Domain` first (banks, churches, schools, "first-" brands), then brand and organisation names (class `Unclassed`), `Package`,
  `Repository`, `Username`. Only names with an ordinal `NUMWORD` or `NUM` token produce anything.
- **Network:** the class editor picks the `NUM` / `NUMWORD` leaf at the structure level; the
  `numeral/<lang>` expert rewrites it at the leaf level through the language's ordinal trie. Both
  directions, `_multi` fallback.
## What it captures

An ordinal number written as a word, as a digit with the language's ordinal suffix, or as a bare
digit: `firstbank` → `1stbank` / `1bank`, `thirdparty` → `3rdparty`, `21stcentury` →
`twentyfirstcentury`, `myfirstsite` → `my1site`, French `premierchoix` → `1erchoix`, German
`erstehilfe` → `1hilfe`, Spanish `primerplano` → `1erplano`. The forms read the same and the choice
between them is a style decision the user cannot recall, so a registered alternative form catches
traffic. Like [cns](cns.md), it is a deliberate construction more than a slip.

The Go teacher (`internal/plugins/variant/ons`) uses the third column of
`datasets/languages/<lang>/numeral.lst` (`1 one first`) and swaps ordinal word ↔ bare digit, chained
as in `cns`. It does not produce suffixed forms (`1st`, `2nd`, `1er`, `1.`), which are the forms
people actually write, and its substring matching produces mid-word nonsense (`secondary` → `2ary`).

## Walkthrough

**Go test case.** From `internal/plugins/variant/ons/ons_test.go`:

```go
// digits and their ordinal words swapped both ways.
func TestGeneratesKnownVariants(t *testing.T) {
	got := ons.Spec(varianttest.Langs()).Gen("myfirstsite")
	want := []string{"my1site"}
	...
```

`varianttest.Langs()` is one fixture language, `xx`, whose numeral table is `1 → one, first` and
`2 → two, second`; Go swaps the ordinal word for the bare digit. The check is a subset
(`varianttest.Missing`). The other tests state rules Rust keeps: never return the input, no
duplicates, empty input gives nothing.

**Parse.** The test input, and a realistic `Domain`:

```
myfirstsite                  firstbank.com
NAME                         HOST (Domain)
└─ CORE_PHRASE               ├─ REGISTRABLE
   ├─ WORD     my            │  └─ LABEL
   ├─ NUMWORD  first         │     └─ CORE
   └─ WORD     site          │        ├─ NUMWORD  first  ─modifies→ bank
                             │        └─ WORD     bank
                             └─ SUFFIX
                                └─ TLD  com
```

**Typo direction.** The structure model substitutes the `NUMWORD` leaf `first`; the `numeral/<lang>`
expert decodes it through the ordinal trie. With the fixture table the only entry is the bare digit,
so `my1site` (the Go `want`) is the single trie path and a training target. For the realistic name,
with the en trie built from `numeral.lst` and the new `ordinal.lst` (illustrative):

```
<typo> <numeral.ordinal> NUMWORD first  →  1st  −0.2 · 1  −2.1     (1stbank.com, 1bank.com)
```

Go only produces the bare digit; the suffixed form, which people actually write, comes from
`ordinal.lst` and the network ranks it first.

**Correction direction.** `<correct> my1site` → `<numeral.ordinal> myfirstsite`, undoing the Go
`want`. On detect, `1stbank.com` decodes through the protected-name trie to
`<numeral.ordinal> firstbank.com`. The numerals-to-digits key maps both to `1bank`.

**Detect** (illustrative):

```
candidate  1stbank.com
target     firstbank.com
kind       numeral.ordinal
tree diff  replace leaf NUMWORD "first" → NUM "1st"  (form pair word → suffixed, en)
log-prob   correct −0.2 · forward −0.2   found by: beam and numerals-to-digits key
intent     0.75 (intentional-leaning prior)
```

## The network

Same shape as [cns](cns.md): a **same-role substitution of an ordinal `NUMWORD` / `NUM` leaf** in
the [tokenizer](../tokenizer.md)'s tag tree, chosen by the class editor's structure level and
rewritten by the `numeral/<lang>` lexical expert with the slot **constrained**. The tagger reads
`second` in `secondhand` as an ordinal word and `second` in `secondary` as part of a `WORD`, which
keeps the teacher's mid-word cases out.

- **Constraint trie:** a query over the ordinal entries of the [lexicon](../lexicon.md)'s `NUMWORD`
  role, loaded from `numeral.lst` and the new `ordinal.lst` (below): for each ordinal value, its
  word forms (with gender and inflection variants where listed), its suffixed digit forms and its
  bare digit. Stored at `models/class/<class>/vocab/numeral.ordinal`, keyed by language. Forms the class cannot
  hold (a `.` inside a domain label) are left out of that class's trie.
- **Typo direction** (`<typo>`, `<numeral.ordinal>`): leaf + neighbouring leaves and roles +
  `Context` `[B, d_ctx]` → N forms with log-probs `[B, N]`, default N = 4. The network learns that
  `1stbank` is far more plausible than `1bank`; the trie guarantees both are real forms.
- **Correction direction** (`<correct>`): observed leaf → kind token, then the intended form:
  `1er` in `1erchoix` → `<numeral.ordinal> premier`.
- **`exhaustive` option:** scores every trie form of the leaf's value.
- **Context fields that matter:** `language` (ordinal words and suffixes are language-specific; more
  so than for cardinals), `ecosystem`, `script`.

`(numeral, lang)` resolves to `models/algo/numeral/<lang>` or `models/algo/numeral/_multi`; the trie
always comes from the language's own tables.

## Lexicon

What this kind reads from and adds to the [lexicon](../lexicon.md), always through the class's
view ([scoped by class](../lexicon.md#scoped-by-class)):

- **Gazetteer roles read:** `NUMWORD` spans; `NUM` spans come from the tokenizer's patterns, not the lexicon.
- **Slot:** Constrained: `NUMWORD where fact.numeral_type = 'ordinal' and language = <lang>`, plus digit-with-suffix forms. The loader sets `numeral_type = 'ordinal'` on the third column of `numeral.lst` (`1 one first`) and on every word of `ordinal.lst`.
- **Existence check:** against the class's existence role ([existence by class](../lexicon.md#existence-by-class)); a correction to a name that does not exist is discarded.
- **Facts used:** Word frequency per language.
- **Adds back:** New ordinal forms per language, as `NUMWORD` entries.

## Training data

- **Ordinal lists (new data):** under the dataset decision, each language gains
  `datasets/languages/<lang>/ordinal.lst`: ordinal words (with gendered and inflected forms) and the
  written suffixes (en `st nd rd th`, fr `er e`, es `º ª` folded to `o a`, de `.`). It is additive
  and shared by Go and Rust; `numeral.lst` and Go's `ons` output are unchanged. Sources are
  Wiktionary and Unicode CLDR ordinal rules (CLDR has the rules, not always the written
  abbreviations), with licences checked before import; hand curation fills the gaps.
- **L0 teacher:** `rust/corpus/ons/<lang>/<class>.jsonl`, filtered to ordinal leaves. Weight 0.5,
  both directions. Covers word ↔ bare digit; suffixed forms come only from `ordinal.lst`.
- **Labels from the world:** co-registration of target and variant in L1 `name` / `package` and zone
  data; known-squat lists. Suffixed forms of "first-" brands in finance are the richest source.
- **Hard negatives:** ordinal words in a non-numeric sense (`secondhand` → `2ndhand` exists but is
  rare; `secondary` must not be tagged at all), for the tagger and the intent head.
- **L0b observed:** almost none, as for cardinals.

## In the DAG

Generate path: **D** canonicalise → **D** split → **NN** tokenize and tag → **NN** structure permute
(same-role substitution of an ordinal leaf) → **NN** `numeral/<lang>`, `<typo>` `<numeral.ordinal>`,
trie-constrained decode → **D** reassemble → **D** merge → **D** dedupe, registry-identity filter → **D** existence check
([lexicon](../lexicon.md): registered or unregistered) → **NN** intent head → **D** emit.

Detect path: **D** canonicalise → **D** split → **NN** tokenize and tag → **NN** `numeral/<lang>`,
`<correct>`, through the ordinal trie → **NN** class editor, `<correct>`, beam over the
protected-name trie → **D** backstop: numerals-to-digits key (ordinal words and suffixed forms both
normalised to the bare digit) ∥ **NN** ANN retrieval → **NN** forward check, `<typo>` → **D** tree diff → **NN** intent head → **D** score / merge → **D** apply-policy → **D** emit.

## Detection

Correction recovers `(firstbank, numeral.ordinal, log-prob)` from `1stbank`. The numerals-to-digits
key catches what the beam misses: `1stbank`, `1bank` and `firstbank` all normalise to `1bank`. It is
a lookup only, never a generator. A name mixing both kinds (`first2` vs `1sttwo`) gets one kind
token per changed leaf.

Evidence: target, each swapped leaf with its role and form pair (`first → 1st`, language `en`),
correction and forward log-probs, which path found it (beam or key), intent score, resolved model
id. The evidence cites the matching [pattern](../networks.md#the-core-types) when one exists (`first → 1st`, token level).

## Evaluation

- **Typo hit-rate@N** (N = 1, 4) of real registered ordinal variants.
- **Teacher-variant recovery / oracle:** with `exhaustive`, the trie reproduces every valid teacher
  output (a **D** test); suffixed forms are reported separately as additions.
- **Correction top-1 / top-5** on known ordinal squats against the protected trie.
- **Beam vs backstop recall**, split by beam, numerals-to-digits key and ANN.
- **Precision on hard negatives:** non-numeric ordinal words (`secondary`, `fourthwall` as a
  phrase), and legitimate sibling brands that use each form.
- Gold-set cases: `1stbank` for `firstbank`, `3rdparty` for `thirdparty`, `1erchoix` for
  `premierchoix`, hard negative `2ndary`.

## Limits and open questions

- Gendered and inflected ordinals (fr `premier` / `première`, es `primero` / `primera` / `primer`,
  de `erste` / `erster` / `ersten`) multiply forms; `ordinal.lst` coverage decides recall.
- Compound ordinals (`twentyfirst`) need composition in the trie, as for cardinals.
- Is the bare-digit form (`1bank`) `numeral.ordinal` or `numeral.cardinal`? This page keeps it
  ordinal because the source leaf is ordinal.

## See also

- [README.md](README.md): the index, directions, the Constrained mode and dataset decisions.
- [cns](cns.md): the cardinal counterpart, the shared network and numerals-to-digits key.
- [../lexicon.md](../lexicon.md): known tokens per role, existence checks.
- [../tokenizer.md](../tokenizer.md): `NUM` / `NUMWORD` tags and the structure model.
- [../networks.md](../networks.md), [../kernel.md](../kernel.md), [../data.md](../data.md),
  [../detection.md](../detection.md).
