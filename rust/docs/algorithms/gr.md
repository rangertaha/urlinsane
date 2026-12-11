# gr — Grapheme Replacement

## Summary

- **Family:** Orthography & sound.
- **Mode:** Learned.
- **Rust kind:** `phonetic.grapheme_replace`.
- **Intent prior:** accidental.
- **Classes:** all word-bearing classes: `Domain`, `Package`, `Repository`, `ContainerImage`,
  `Username`, `Email`, `Entity`.

## What it captures

One grapheme (a letter or a letter group that writes one sound) replaced by another that writes the
same or a nearby sound: `phone` → `fone`, `photo` → `foto`, `quick` → `kwik`, `back` → `bak`,
`city` → `sity`, `xpress` → `ekspress`, `light` → `lite`, `night` → `nite`, `Schuh` → `Shuh` (de),
`qualité` → `kalité` (fr). The result reads aloud as the target, so a user who hears or half-reads
the name accepts it, and a brand that already uses a respelling (`Lyft`, `Flickr`) makes the
pattern look normal.

**What the teacher does is broader and cruder.** `internal/plugins/variant/gr` takes
`datasets/languages/<lang>/grapheme.lst`, which is the language's alphabet one letter per line (en
`a`–`z`, ru `а`–`я`, ja 92 kana), and replaces every position with every letter: `abc` → `bbc`,
`cbc`, `aac`, ... That is arbitrary single-letter substitution, most of which sounds nothing like the
target and is already covered by [acs](acs.md) and the character-edit kinds. In Rust the kind is
narrowed to its useful meaning, sound-preserving grapheme substitution, and the teacher becomes a
candidate pool rather than ground truth.

## The network

**Lives in `phonetic/<lang>`**, not `misspelling/<lang>`. What makes `fone` a good variant of
`phone` is that both decode to `/foʊn/`. That is a grapheme ↔ phoneme fact, and the phonetic model
already learns the language's grapheme–phoneme alignment from a pronunciation lexicon. Placing it in
the misspelling model would need observed misspellings of every respelling, which do not exist.
Contrast [vs](vs.md), which is a spelling choice among sounds the writer already hears right.

`phonetic/<lang>` is the pair described in [hs](hs.md): a **G2P encoder** (graphemes → IPA phonemes)
and a **P2G decoder** (phonemes → graphemes), both char seq2seq instances.

- **G2P:** span chars `[B, L]` (L ≤ 64) + `Context` `[B, d_ctx]` → phoneme logits `[B, P, V_ipa]`
  (P ≤ 64, V_ipa ≈ 160 shared IPA symbols), plus a monotonic grapheme–phoneme alignment `[B, L, P]`.
- **P2G with constraint:** for `gr`, the decoder is run with the kind token
  `<phonetic.grapheme_replace>` and **teacher-forced on every grapheme chunk except one**: it rewrites
  one aligned chunk (`ph` ↔ `/f/`) and keeps the rest. Output: N rewrites with log-probs `[B, N]`,
  default N = 16.
- **Context fields that matter:** `language` (which orthography's grapheme–phoneme rules apply),
  `script` (no Latin respellings inside a Cyrillic name unless the class allows mixed script).

`(phonetic, lang)` resolves to `models/algo/phonetic/<lang>` or `models/algo/phonetic/_multi`.

## Training data

- **Pronunciation lexicon:** per-language `(word, IPA)` from WikiPron (CC BY-SA, Wiktionary), the
  same source the cross-language homophone list was derived from. Trains G2P and P2G. Shared with
  [hs](hs.md) and [xhs](xhs.md).
- **L0 teacher:** `rust/corpus/gr/<lang>/<class>.jsonl`, all single-letter replacements. Filtered:
  a teacher pair is kept as a positive only when G2P gives candidate and target phoneme sequences
  within phoneme edit distance 1; the rest are relabelled as negatives for this kind (they belong to
  the character-edit kinds). This turns a uniform pool into a labelled one.
- **L0b observed:** mined pairs whose alignment is a multi-letter-for-letter substitution with
  matching sound (`nite` / `night`), and brand respellings collected from registries.
- **Weighting:** lexicon 1.0, filtered teacher 0.3, observed 1.0.

## In the DAG

Generate path: **D** canonicalise → **D** split → **D** resolve `(phonetic, lang)` → **NN** G2P →
**NN** P2G constrained decode, `<phonetic.grapheme_replace>` → **NN** G2P round-trip on each rewrite
→ **D** keep rewrites whose phonemes match the source within distance 1 → **D** splice → **NN**
class char LM rank → **D** merge → **D** dedupe → emit.

Detect path: **D** canonicalise → **NN** confusability encoder → **NN** ANN retrieval → **NN**
edit-op tagger → **NN** kind head → **NN** G2P on candidate and target → **D** phoneme alignment
and distance → **NN** intent head → **D** score / merge → **D** apply-policy → **D** emit.

## Detection

The tagger reports one contiguous substitution, possibly of unequal length (`ph` → `f`), and G2P
maps both strings to the same or near-same phonemes. That pair of facts is what the kind head learns
as `phonetic.grapheme_replace`, and it distinguishes `fone` (sound kept) from `pone` (a letter
substitution that changes sound, which falls to the character-edit kinds). Evidence: target, the
grapheme pair and position (`ph → f` at 0), both IPA strings, phoneme distance, kind probability,
language, resolved model id.

## Evaluation

- **Hit-rate@N** (N = 5, 16) on held-out respellings and observed sound-preserving pairs.
- **Teacher-variant recovery** on the *filtered* teacher set only; recovery on the raw set is
  expected to be low and is not a goal.
- **Observed-pair recall** on detect with kind `phonetic.grapheme_replace`.
- **Precision on hard negatives:** legit respelled brands and their dictionary words (`lyft` /
  `lift`, `flickr` / `flicker`) in the registry where both are legitimately in use, and real words
  that differ by a sound-preserving swap (`sent` / `cent`).
- Gold-set cases: `fone`, `foto`, `kwik`, `nite`, `ekspress`.

## Limits and open questions

- Narrowing the kind changes what `gr` means relative to the Go tool. Generation of arbitrary letter
  substitution stays available through the character-edit kinds; is that enough for users who
  select `gr` expecting the old breadth?
- The `grapheme.lst` files are alphabets, not grapheme inventories. A per-language list of real
  multi-letter graphemes (`ph`, `ch`, `sch`, `ck`, `qu`) would help the constraint; derive it from
  WikiPron alignments or curate it?
- G2P on names (not dictionary words) is unreliable, especially brand coinages. How much does a
  wrong G2P hurt the round-trip filter?
- The boundary with [hs](hs.md) is fuzzy: a whole-word respelling is a homophone. Rule: one aligned
  chunk is `gr`, a whole listed word is `hs`.

## See also

- [README.md](README.md): the index, modes and kind head.
- [hs](hs.md): the `phonetic/<lang>` G2P / P2G pair in full.
- [gi](gi.md): the insertion counterpart.
- [vs](vs.md): the orthographic counterpart in `misspelling/<lang>`.
- [../networks.md](../networks.md), [../kernel.md](../kernel.md), [../data.md](../data.md),
  [../detection.md](../detection.md).
