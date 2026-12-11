# vs — Vowel Swapping

## Summary

- **Family:** Orthography & sound.
- **Mode:** Learned.
- **Rust kind:** `misspelling.vowel`.
- **Intent prior:** accidental.
- **Classes:** all word-bearing classes: `Domain`, `Package`, `Repository`, `ContainerImage`,
  `Username`, `Email`, `Entity`.

## What it captures

One vowel written as another: `google` → `gaogle`, `example` → `ixample`, `definite` → `definate`,
`separate` → `seperate`, `independent` → `independant`, `calendar` → `calender`. The teacher also
emits the systematic form where every occurrence of a vowel changes (`google` → `gaagle`), which is
rarer but registrable.

It fools people because unstressed vowels carry little information. In English most of them reduce
to a schwa, so `-ant` / `-ent`, `-able` / `-ible` and `-er` / `-ar` are spelled from memory, not from
sound, and a reader skimming the consonant skeleton (`g_gl_`) does not check them. The effect is
language-specific: it is strong in English, Danish and Russian (vowel reduction), weak in Spanish and
Italian, where spelling follows sound, and different again in Arabic, where short vowels are not
written at all and the vowel inventory (`ا و ي ى`) is the long vowels and their carriers.

The Go teacher (`internal/plugins/variant/vs`) substitutes each vowel in
`datasets/languages/<lang>/vowel.lst` (en `a e i o u`, de adds `ä ö ü`, ja is kana) for every other,
one position at a time plus the all-occurrences form. That is a uniform distribution over a closed
inventory. Real vowel errors are not uniform: `e` ↔ `a` in a suffix is common, `u` → `i` in a stressed
syllable is not.

## The network

**Lives in `misspelling/<lang>`**, not `phonetic/<lang>`. A vowel swap is an orthographic error: the
writer usually hears the right word and spells the reduced vowel wrong. The phonetic model would
call `definate` and `definite` the same sound and could not rank which spelling people write; the
misspelling model is trained on exactly those observed choices. Sharing the network with
[cm](cm.md) also means vowel errors in the observed corpus teach both kinds.

The network is the `misspelling/<lang>` **char seq2seq** described in [cm](cm.md), driven with the
kind token `<misspelling.vowel>`:

- **Input:** span chars `[B, L]` (L ≤ 64), kind token, `Context` `[B, d_ctx]`.
- **Vowel mask:** the language's vowel inventory (the `vowel` relation in L1, loaded from
  `vowel.lst`) becomes a per-position mask `[B, L]` added as an input feature, so the decoder knows
  which positions may change. A **D** check after sampling rejects any rewrite whose diff touches a
  non-vowel position; the kind stays exact even when the network drifts.
- **Output:** N rewrites with log-probs `[B, N]`, default N = 16 (the space per word is small).
- **Context fields that matter:** `language` and `script` (they choose the network and the vowel
  inventory); `ecosystem` a little.

`(misspelling, lang)` resolves to `models/algo/misspelling/<lang>` or `models/algo/misspelling/_multi`.
On `_multi` the vowel mask still comes from the language's own `vowel` relation, so a language with
a vowel list but no model still gets correctly shaped output.

## Training data

- **L0 teacher:** `rust/corpus/vs/<lang>/<class>.jsonl`. Every vowel substitution, uniform. Used with
  low weight (0.2) so the network learns the shape and coverage, not the distribution.
- **L0b observed:** the subset of mined `typo → correction` pairs (Wikipedia revisions, GitHub Typo
  Corpus, Birkbeck) and of `misspelling.lst` pairs whose alignment is one or more vowel-for-vowel
  substitutions. Weight 1.0. This is what gives `-ant` / `-ent` its real probability.
- **Negatives:** vowel swaps that make a different real word (`bat` / `bet`, `form` / `farm`) are
  kept as kind-head positives but marked for the intent head as ambiguous: the result is often a
  legitimate distinct name.
- **Splits:** by correct word, as in [cm](cm.md).

## In the DAG

Generate path: **D** canonicalise → **D** split → **D** resolve `(misspelling, lang)` → **D** build
vowel mask from the `vowel` relation → **NN** `misspelling/<lang>` seq2seq, `<misspelling.vowel>` →
**D** vowel-only diff check → **D** splice into name → **NN** class char LM rank → **D** merge →
**D** dedupe → emit.

Detect path: **D** canonicalise → **NN** confusability encoder → **NN** ANN retrieval → **NN**
edit-op tagger → **NN** kind head → **D** vowel-only diff check against the target → **NN**
`misspelling/<lang>` teacher-forced score → **NN** intent head → **D** score / merge → **D**
apply-policy → **D** emit.

## Detection

The tagger's path is all `substitute` ops, and every substituted position holds a vowel of the
language on both sides. The kind head names `misspelling.vowel`; the deterministic check makes the
label exact. The seq2seq score separates the plausible (`independant`) from the uniform-but-rare
(`indupendent`). Evidence: target, positions and vowel pairs (`e → a` at 9), whether the swap was
single or systematic, kind probability, seq2seq log-prob, language, resolved model id.

## Evaluation

- **Hit-rate@N** (N = 5, 16) on held-out observed vowel misspellings.
- **Teacher-variant recovery:** expected to be partial by design; report it, do not gate on it.
- **Observed-pair recall** on detect, with kind `misspelling.vowel`.
- **Precision on hard negatives:** vowel-distinct real words (`bat` / `bet`, `form` / `farm`),
  registry pairs that differ by one vowel where both names are old, popular and independently
  maintained (mined from L1 `package`), and names in Spanish or Italian where the swap changes the
  sound and so is less likely accidental.
- Gold-set cases: `definate`, `seperate`, `independant`, `calender`, `gaogle`.

## Limits and open questions

- Accented vowels (`é` / `e`, `ü` / `u`) sit between this kind and [cm](cm.md) (accent dropping).
  Which kind owns them? Proposal: dropping a diacritic is `misspelling.word`, swapping base vowels is
  `misspelling.vowel`.
- `y` and `w` act as vowels in some languages and positions; the inventory is a flat list.
- For abjads (Arabic, Hebrew) the inventory is long vowels and matres lectionis; omission of a
  vowel letter is more common than substitution. Does vs need an omit op there?
- The systematic (all occurrences) form has almost no observed support. Keep it only from the
  teacher at low weight, or drop it?

## See also

- [README.md](README.md): the index, modes and kind head.
- [cm](cm.md): the shared `misspelling/<lang>` network.
- [gr](gr.md): sound-preserving grapheme swaps, the phonetic counterpart.
- [../networks.md](../networks.md), [../kernel.md](../kernel.md), [../data.md](../data.md),
  [../detection.md](../detection.md).
