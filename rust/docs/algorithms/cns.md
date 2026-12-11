# cns — Cardinal Substitution

## Summary

- **Family:** Orthography & sound.
- **Mode:** Hybrid.
- **Rust kind:** `numeral.cardinal`.
- **Intent prior:** intentional-leaning.
- **Classes:** `Domain` first, then `Package`, `Repository`, `Username`, `Entity`, `ContainerImage`.
  Only names that contain a digit or a cardinal number word produce anything.

## What it captures

A cardinal number written as digits instead of a word, or the reverse: `file2` → `filetwo`,
`onetwothree` → `123`, `7eleven` → `seveneleven`, `fiveguys` → `5guys`, `3m` → `threem`,
`twentyfour7` → `247`, German `einsundeins` → `1und1`, French `troissuisses` → `3suisses`. Both forms
read and sound the same, so a user who heard the name, or remembers its meaning, cannot tell which
one is real.

It is intentional-leaning: the swap is a deliberate construction and rarely a slip of the hand. The
accidental route exists (a user hears "seven eleven" and types the words), which is why the prior is
"leaning" and the intent head decides from context.

The Go teacher (`internal/plugins/variant/cns`) walks `datasets/languages/<lang>/numeral.lst` (lines
like `1 one first`, 111 languages; English covers 0–24, the tens, hundred, thousand, million,
billion) in both directions, chaining swaps so `onetwothree` reaches `123`. It matches substrings
anywhere, so it also emits `kitten` → `kit10` and `money` → `m1y`, and it needed several fixes to
stop runaway rewrites on such data.

## The network

The **space is a closed table**, so a network does not generate it. Hybrid mode:

- **D enumerator** `numeral.cardinal`: reads the L1 `numeral` relation for the language (loaded from
  `numeral.lst`) and proposes every digit ↔ word swap whose source occurs in the name, applying each
  table entry at most once per path, plus compositions the table implies (`twenty` + `four` → `24`).
  It marks each proposal with whether the matched span sits on a token boundary (from the class
  segmenter) and how many swaps it chained. Output: a candidate set, typically under 50 per name.
- **NN ranker** `numeral/<lang>`: a small cross-encoder that scores `P(variant | target, context)`
  for each enumerated candidate.
  - Input: target chars `[B, L]` and candidate chars `[B, L]` (L ≤ 64), a swap-span mask `[B, L]`,
    enumerator features `[B, f]` (boundary flag, chain length, direction digit→word or word→digit),
    `Context` `[B, d_ctx]`.
  - Body: bidirectional char encoder (d = 128, 2 layers) over the concatenated pair with
    cross-attention; pooled to `[B, d]`.
  - Output: a logit `[B, 1]`, trained with a listwise softmax over each target's enumerated set, so
    scores are comparable within a name.
  - The class char LM score of the candidate is a further input feature, not a separate stage.
- **Context fields that matter:** `language` (which numeral table and which ranker), `ecosystem`
  (digits are common in package names, `log4j`, `web3`, less so in brand domains), `script`
  (Arabic-Indic and Devanagari digits are distinct code points; canonicalisation decides whether they
  count).

`(numeral, lang)` resolves to `models/algo/numeral/<lang>` or `models/algo/numeral/_multi`. The
enumerator always uses the language's own table, so `_multi` only changes ranking quality, never the
candidate set.

## Training data

- **L0 teacher:** `rust/corpus/cns/<lang>/<class>.jsonl`. Its variants define the candidate sets
  (the enumerator reproduces them), not the labels.
- **Labels from the world:** a candidate is a positive when it exists as a registered name next to
  its target (L1 `name` and `package` rows, zone data for domains), or appears in known-squat lists
  and advisories. Enumerated candidates that never appear are soft negatives.
- **Hard negatives:** mid-word matches that make nonsense (`kit10`, `m1y`, `of10` from `often`), and
  legit pairs where both forms are independent products.
- **L0b observed:** almost none; this is not a kind people produce by accident in text.
- **Weighting:** positives up-weighted by target popularity; soft negatives down-weighted (absence
  is weak evidence).

## In the DAG

Generate path: **D** canonicalise → **D** split → **D** numeral enumerator (language's `numeral`
table) → **NN** `numeral/<lang>` ranker → **D** top-k by score and policy threshold → **D** merge →
**D** dedupe → emit.

Detect path: **D** canonicalise → **NN** confusability encoder → **NN** ANN retrieval (with a **D**
numeral-normalised lookup in parallel: rewrite all numerals to digits, then exact-match against
protected targets normalised the same way) → **NN** edit-op tagger → **NN** kind head → **NN**
`numeral/<lang>` ranker score → **NN** intent head → **D** score / merge → **D** apply-policy →
**D** emit.

The normalised lookup matters: `seveneleven` and `7eleven` are far apart by edit distance and the
encoder may miss them; after normalisation they are equal.

## Detection

Candidate and target become identical after numeral normalisation in the language, and the tagger's
path is one replaced span per numeral. The kind head names `numeral.cardinal` (and not
`numeral.ordinal`, by which table column matched). Evidence: target, each swapped span with its
table entry (`7 ↔ seven`, language `en`), direction, whether the span is on a token boundary, ranker
score, kind probability, intent score, resolved model id.

## Evaluation

- **Hit-rate@N** (N = 1, 5) of real registered numeral variants among the ranker's top N.
- **Teacher-variant recovery:** the enumerator must reproduce 100 % of the teacher's valid variants
  (a **D** test, not a model metric); report which teacher outputs it drops by design (runaway or
  mid-word chains).
- **Observed-pair recall** on detect for known numeral squats, through the normalised lookup.
- **Precision on hard negatives:** mid-word matches and legit digit/word sibling brands.
- Gold-set cases: `seveneleven` for `7eleven`, `5guys` for `fiveguys`, hard negative `kit10`.

## Limits and open questions

- Compositional numbers beyond the table (`twentyfive` ↔ `25`, `hundredandone`): compose in the
  enumerator per language grammar, or extend the table?
- Leetspeak and sound-alike digits (`4` for `for`, `2` for `to`, `8` in `gr8`) are not cardinals;
  they belong to [hs](hs.md) or a separate kind. Should the enumerator emit them under another label?
- Native digit systems (Arabic-Indic, Devanagari, CJK numerals `一二三`): which ones the
  canonicaliser folds into ASCII decides whether they are this kind or [hr](hr.md).
- Positives from co-registration are biased towards domains; packages have few labelled examples.

## See also

- [README.md](README.md): the index, the Hybrid mode and kind head.
- [ons](ons.md): the ordinal counterpart on the same table and ranker.
- [../networks.md](../networks.md): char LM and the intent head.
- [../kernel.md](../kernel.md), [../data.md](../data.md), [../detection.md](../detection.md).
