# ons — Ordinal Substitution

## Summary

- **Family:** Orthography & sound.
- **Mode:** Hybrid.
- **Rust kind:** `numeral.ordinal`.
- **Intent prior:** intentional-leaning.
- **Classes:** `Domain` first (banks, churches, schools, "first-" brands), then `Entity`, `Package`,
  `Repository`, `Username`. Only names with an ordinal word or an ordinal digit form produce anything.

## What it captures

An ordinal number written as a word, as a digit with the language's ordinal suffix, or as a bare
digit: `firstbank` → `1stbank` / `1bank`, `thirdparty` → `3rdparty`, `21stcentury` →
`twentyfirstcentury`, `myfirstsite` → `my1site`, French `premierchoix` → `1erchoix`, German
`erstehilfe` → `1hilfe`, Spanish `primerplano` → `1erplano`. The forms are read the same way and the
choice between them is a style decision the user cannot recall, which is why a registered alternative
form catches traffic. Like [cns](cns.md), it is a deliberate construction more than a slip.

The Go teacher (`internal/plugins/variant/ons`) uses the third column of
`datasets/languages/<lang>/numeral.lst` (`1 one first`) and swaps ordinal word ↔ bare digit, chained
as in `cns`. It does not produce suffixed forms (`1st`, `2nd`, `1er`, `1.`), which are the forms
people actually write, and its substring matching produces mid-word nonsense the same way `cns` does
(`secondary` → `2ary`).

## The network

Hybrid, like [cns](cns.md), and sharing its ranker.

- **D enumerator** `numeral.ordinal`: reads the ordinal column of the L1 `numeral` relation plus a
  small per-language **ordinal-suffix table** (en `st nd rd th`, fr `er e`, es `º ª` folded to `o a`,
  de `.`) and proposes, for each ordinal found in the name, the word form, the suffixed digit form and
  the bare digit form, in both directions. The suffix table is new curated data, a few lines per
  language, and lives beside `numeral.lst`. Forms the class cannot hold (a `.` inside a domain label)
  are dropped by the class's canonicalisation rules. Each proposal carries a boundary flag, the form
  pair (`word → suffixed`, `word → bare`, ...) and the chain length.
- **NN ranker** `numeral/<lang>`: the same cross-encoder as [cns](cns.md) (target and candidate chars
  `[B, L]`, swap-span mask `[B, L]`, enumerator features `[B, f]` now including the form pair,
  `Context` `[B, d_ctx]` → logit `[B, 1]`, listwise softmax per target). One network per language
  serves both numeral kinds; the form-pair feature lets it learn that `1stbank` is far more plausible
  than `1bank`.
- **Context fields that matter:** `language` (ordinal words and suffixes are language-specific; this
  matters more than for cardinals), `ecosystem`, `script`.

`(numeral, lang)` resolves to `models/algo/numeral/<lang>` or `models/algo/numeral/_multi`. As with
`cns`, the candidate set always comes from the language's own tables.

## Training data

- **L0 teacher:** `rust/corpus/ons/<lang>/<class>.jsonl`. Defines the word ↔ bare-digit part of the
  candidate sets; the suffixed forms come only from the enumerator.
- **Labels from the world:** co-registration of target and variant in L1 `name` / `package` and zone
  data; known-squat lists. Suffixed forms of "first-" brands in finance are the richest source.
- **Hard negatives:** mid-word matches, and ordinal words used in a non-numeric sense where the
  digit form is odd (`secondhand` → `2ndhand` exists but is rare; `secondary` → `2ary` or
  `2ndary` is nonsense).
- **L0b observed:** almost none, as for cardinals.
- **Weighting:** as [cns](cns.md): popularity-weighted positives, down-weighted soft negatives.

## In the DAG

Generate path: **D** canonicalise → **D** split → **D** ordinal enumerator (`numeral` ordinal column
+ suffix table) → **D** class-form filter → **NN** `numeral/<lang>` ranker → **D** top-k and
threshold → **D** merge → **D** dedupe → emit.

Detect path: **D** canonicalise → **NN** confusability encoder → **NN** ANN retrieval, with the **D**
numeral-normalised lookup in parallel (ordinal words and suffixed forms both normalised to the bare
digit) → **NN** edit-op tagger → **NN** kind head → **NN** `numeral/<lang>` ranker score → **NN**
intent head → **D** score / merge → **D** apply-policy → **D** emit.

## Detection

Candidate and target are equal after ordinal normalisation, and the matched table column is the
ordinal one; the kind head names `numeral.ordinal`. A name mixing both (`first2` vs `1sttwo`) gets
both kinds; the kind head is multi-label. Evidence: target, each swapped span and its form pair
(`first → 1st`, language `en`), boundary flag, ranker score, kind probability, intent score, resolved
model id.

## Evaluation

- **Hit-rate@N** (N = 1, 5) of real registered ordinal variants in the ranker's top N.
- **Teacher-variant recovery:** the enumerator reproduces every valid teacher output (a **D** test);
  suffixed forms are reported separately as additions.
- **Observed-pair recall** on detect through the normalised lookup.
- **Precision on hard negatives:** non-numeric ordinal words (`secondary`, `fourthwall` as a
  phrase), mid-word matches, and legitimate sibling brands that use each form.
- Gold-set cases: `1stbank` for `firstbank`, `3rdparty` for `thirdparty`, `1erchoix` for
  `premierchoix`, hard negative `2ndary`.

## Limits and open questions

- The suffix table is new data. Curate it by hand for the languages with ordinal suffixes, or derive
  it from Unicode CLDR ordinal rules (CLDR has the rules, not always the written abbreviations)?
- Gendered and inflected ordinals (fr `premier` / `première`, es `primero` / `primera` / `primer`,
  de `erste` / `erster` / `ersten`) multiply forms; the table lists some, not all.
- Compound ordinals (`twentyfirst`) need composition, as for cardinals.
- Should the bare-digit form (`1bank`) be `numeral.ordinal` or `numeral.cardinal`? It is an ordinal
  word replaced by a cardinal digit; this page keeps it ordinal because the source span is ordinal.

## See also

- [README.md](README.md): the index, the Hybrid mode and kind head.
- [cns](cns.md): the cardinal counterpart, the shared ranker and normalised lookup.
- [../networks.md](../networks.md), [../kernel.md](../kernel.md), [../data.md](../data.md),
  [../detection.md](../detection.md).
