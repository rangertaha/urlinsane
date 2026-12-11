# hs — Homophone Substitution

## Summary

- **Family:** Orthography & sound.
- **Mode:** Learned.
- **Rust kind:** `phonetic.homophone`.
- **Intent prior:** accidental-leaning.
- **Classes:** all word-bearing classes; strongest for `Domain` and `Entity` (names that are spoken,
  advertised on radio and podcasts, or dictated), useful for `Package` and `Repository` names built
  from dictionary words.

## What it captures

A word in the name replaced by another spelling of the same sound: `meet` → `meat`, `peak` →
`peek` / `pique`, `son` → `sun`, `cruise` → `crews`, `rumor` → `roomer`, `poll` → `pole`,
`find` → `fined`. Within a name: `sunshop` → `sonshop`, `peakdesign` → `peekdesign`. In German
`mehr` / `meer`, in French `vert` / `verre` / `vers` / `ver`, in Japanese the kana / kanji readings
of one sound.

It fools people at the point where a name passes through speech: an ad read aloud, a URL told over
the phone, a voice assistant, a colleague saying "install the meet package". The listener has a
sound, not a spelling, and picks the spelling they know best. It is mostly accidental, but
attackers register homophones of spoken brands on purpose, hence accidental-leaning.

The Go teacher (`internal/plugins/variant/hs`) swaps whole words found in
`datasets/languages/<lang>/homophone.lst` (en 487 groups, de 230, fr 117, ru 37) with the other
members of their group. The lists also hold symbol words (`dot .`, `at @`, `dash -`, `punkt .`,
`arobase @`), which are spoken forms of separators rather than homophones.

## The network

`Algorithm` id `phonetic`, network `phonetic/<lang>`: two **char seq2seq** instances sharing one IPA
phoneme vocabulary across all languages.

- **G2P encoder-decoder:** graphemes → phonemes. Input span chars `[B, L]` (L ≤ 64) + `Context`
  `[B, d_ctx]`; output phoneme sequence logits `[B, P, V_ipa]` (P ≤ 64, V_ipa ≈ 160 IPA symbols,
  stress, length and syllable marks stripped) and a monotonic alignment `[B, L, P]`. Encoder d = 256,
  4 layers.
- **P2G encoder-decoder:** phonemes → graphemes, in the same language. Input `[B, P]` + `Context`;
  output N sampled spellings with log-probs `[B, N]`, default N = 32, kind token
  `<phonetic.homophone>`.
- **Homophones are different spellings that decode from the same phoneme sequence.** Generation is
  G2P(target) → P2G sample → keep spellings ≠ target whose G2P maps back to the same phonemes
  (cycle consistency). That is the whole mechanism: no list lookup at run time.
- **Context fields that matter:** `language` above all (the same letters sound different in each
  language and pick the model); `script`; `ecosystem` lightly (spoken-name exposure differs).

`(phonetic, lang)` resolves to `models/algo/phonetic/<lang>` or `models/algo/phonetic/_multi`. The
`_multi` model takes a language tag token and is trained on all languages; it is weaker on P2G
(spelling conventions are language-specific) than on G2P. The same pair also serves [gr](gr.md),
[gi](gi.md) and, chained across languages, [xhs](xhs.md).

Symbol words (`dot` ↔ `.`) are a closed table, not a sound model. They are served by a **D** lookup
over the L1 `homophone` relation rows that map to a symbol, and their rewrites are labelled
`phonetic.homophone` with a `symbol` flag.

## Training data

- **Pronunciation lexicon (open question which):** WikiPron per-language `(word, IPA)` from
  Wiktionary, CC BY-SA. Trains G2P and P2G. It is the same source the repo's
  `datasets/phonetics/homophone.lst` was derived from. Alternatives per language: CMUdict (en),
  ipa-dict, Lexique (fr).
- **Homophone lists:** `datasets/languages/<lang>/homophone.lst` groups, as positive pairs for the
  cycle and the kind head, and as a check that P2G ranks group members high. Weight 1.0.
- **Lexicon-derived homophones:** every set of lexicon words sharing one IPA string is a homophone
  group; this multiplies the curated lists by one to two orders of magnitude.
- **L0 teacher:** `rust/corpus/hs/<lang>/<class>.jsonl`, the list swaps embedded in class names.
  Weight 0.5; mainly for class conditioning.
- **L0b observed:** mined corrections where the alignment is a whole-word homophone swap
  (`there` / `their` style edits in revision histories).
- **Negatives:** near-homophones (minimal pairs: `ship` / `sheep`) for the kind head, so it does not
  call every rhyme a homophone.

## In the DAG

Generate path: **D** canonicalise → **D** split (word spans) → **D** resolve `(phonetic, lang)` →
**NN** G2P → **NN** P2G sample, `<phonetic.homophone>` → **NN** G2P round trip → **D** keep exact
phoneme matches → **D** symbol-word lookup (parallel branch) → **D** splice → **NN** class char LM
rank → **D** merge → **D** dedupe → emit.

Detect path: **D** canonicalise → **D** split → **NN** confusability encoder → **NN** ANN retrieval
→ **NN** edit-op tagger → **NN** kind head → **NN** G2P on the differing word span of candidate and
target → **D** phoneme comparison → **NN** intent head → **D** score / merge → **D** apply-policy
→ **D** emit.

## Detection

The tagger shows a word-level replacement (often several ops in one span) and G2P gives the two spans
the same phonemes. The kind head names `phonetic.homophone`; the phoneme match is the proof. The
confusability encoder is trained on the variant graph with phonetic edges, so a homophone pair with
large edit distance (`crews` / `cruise`, distance 4) still retrieves; edit-distance prefilters alone
would miss it. Evidence: target, replaced span pair, the shared IPA string, P2G log-prob of the
candidate spelling, kind probability, language, resolved model id.

## Evaluation

- **Hit-rate@N** (N = 10, 32): share of held-out homophone group members recovered from another
  member. Split by group, so test groups are unseen.
- **Teacher-variant recovery** of the list swaps on test-split names.
- **Observed-pair recall** on detect for held-out homophone pairs, including high-edit-distance ones.
- **Precision on hard negatives:** minimal pairs and rhymes, and real distinct names that happen to be
  homophones and are both legit (`sun` / `son` libraries, `pole` / `poll` products).
- Gold-set cases: `meat` for `meet`, `crews` for `cruise`, `peek` for `peak`, `dot` for `.` in a
  domain label.

## Limits and open questions

- Which pronunciation lexicon per language, and is CC BY-SA compatible with shipping trained weights
  embedded in the binary? Needs a licence decision.
- G2P is trained on dictionary words; names are compounds and coinages. Segmenting first helps, but
  `peakdesign` vs `pea-kdesign` segmentation errors propagate.
- Accent and dialect: `cot` / `caught` are homophones for some English speakers and not others. One
  model per language flattens this; a dialect tag in `Context` is possible but has no data yet.
- Do symbol words belong here or in the token-structure family ([sep](sep.md))?
- Japanese and Chinese homophony is between characters with the same reading; does the char-level
  P2G handle logographic output well enough, or do they need a reading-to-character table?

## See also

- [README.md](README.md): the index, modes and kind head.
- [xhs](xhs.md): the same pair chained across two languages.
- [gr](gr.md), [gi](gi.md): sub-word sound-preserving edits on the same network.
- [../networks.md](../networks.md), [../kernel.md](../kernel.md), [../data.md](../data.md),
  [../detection.md](../detection.md).
