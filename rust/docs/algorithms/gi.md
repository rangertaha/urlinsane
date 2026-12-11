# gi — Grapheme Insertion

## Summary

- **Family:** Orthography & sound.
- **Mode:** Learned.
- **Rust kind:** `phonetic.grapheme_insert`.
- **Intent prior:** accidental.
- **Classes:** all word-bearing classes: `Domain`, `Package`, `Repository`, `ContainerImage`,
  `Username`, `Email`, `Entity`.

## What it captures

A grapheme added to a name without changing how it sounds: a silent letter (`nome` → `gnome`,
`rite` → `write`), a doubled consonant (`travel` → `travell`, `bitly` → `bittly`), a regional or
archaic spelling (`color` → `colour`, `program` → `programme`, `shop` → `shoppe`), or a restored vowel
in a vowel-dropped brand (`tumblr` → `tumbler`, `flickr` → `flicker`). Spoken aloud the variant is
the target; read quickly it is the target with one letter of noise. Brands that drop letters on
purpose make the reverse direction the dangerous one: users who type the dictionary word land on the
squat.

**The teacher is broader.** `internal/plugins/variant/gi` inserts every letter of
`datasets/languages/<lang>/grapheme.lst` (which is the alphabet) at every position: `ab` → `aab`,
`cab`, `abc`, ... That is uniform single-letter insertion, mostly sound-changing, and overlaps
[aci](aci.md) and [cr](cr.md). In Rust the kind means sound-preserving insertion and the teacher is a
filtered candidate pool, exactly as for [gr](gr.md).

## The network

**Lives in `phonetic/<lang>`**, for the reason given in [gr](gr.md): what makes an insertion good is
that it leaves the phoneme sequence unchanged, which is a grapheme ↔ phoneme fact the phonetic model
learns from a pronunciation lexicon. Silent letters in particular are invisible to an orthographic
model but explicit in a G2P alignment, where they align to no phoneme.

The network is the `phonetic/<lang>` G2P / P2G pair (see [hs](hs.md)), driven with the kind token
`<phonetic.grapheme_insert>`:

- **G2P:** span chars `[B, L]` (L ≤ 64) + `Context` `[B, d_ctx]` → phonemes `[B, P, V_ipa]` and
  alignment `[B, L, P]`.
- **P2G constrained decode:** teacher-forced on the source graphemes; at each aligned boundary the
  decoder may emit extra graphemes that align to the empty phoneme. One insertion site per rewrite.
  Output: N rewrites with log-probs `[B, N]`, default N = 16.
- **Context fields that matter:** `language` (`colour` is British English, `programme` British and
  French-influenced), `script`.

`(phonetic, lang)` resolves to `models/algo/phonetic/<lang>` or `models/algo/phonetic/_multi`.
Regional variants (en-GB / en-US) are a language tag, not a separate model, unless the data shows
they need one.

## Training data

- **Pronunciation lexicon:** WikiPron `(word, IPA)` per language, shared with [gr](gr.md),
  [hs](hs.md), [xhs](xhs.md). Silent letters come out of its alignments.
- **Spelling-variant pairs:** regional variants (`color` / `colour`) mined from Wiktionary
  "alternative spelling" links, weight 1.0.
- **L0 teacher:** `rust/corpus/gi/<lang>/<class>.jsonl`, every insertion. Filtered by G2P round trip:
  pairs whose phoneme sequences are identical are positives (weight 0.3), the rest are negatives for
  this kind.
- **L0b observed:** mined pairs whose alignment is one insertion with an unchanged sound, and
  vowel-dropped brand / dictionary-word pairs from registries.

## In the DAG

Generate path: **D** canonicalise → **D** split → **D** resolve `(phonetic, lang)` → **NN** G2P →
**NN** P2G constrained decode, `<phonetic.grapheme_insert>` → **NN** G2P round-trip → **D** keep
rewrites with identical phonemes → **D** splice → **NN** class char LM rank → **D** merge → **D**
dedupe → emit.

Detect path: **D** canonicalise → **NN** confusability encoder → **NN** ANN retrieval → **NN**
edit-op tagger → **NN** kind head → **NN** G2P on candidate and target → **D** phoneme alignment
→ **NN** intent head → **D** score / merge → **D** apply-policy → **D** emit.

## Detection

The tagger reports a single `insert` run (one or two letters), and G2P maps candidate and target to
the same phonemes, with the inserted graphemes aligned to nothing. The kind head names
`phonetic.grapheme_insert`. A single inserted letter that changes sound (`goolgle`) is left to the
keyboard and character-edit kinds. Evidence: target, inserted graphemes and position, both IPA
strings, the empty-phoneme alignment, kind probability, language, resolved model id.

The insertion is often the *target's* missing letters, so detect evaluates both directions:
`tumbler` as a candidate against protected `tumblr` is the same kind.

## Evaluation

- **Hit-rate@N** (N = 5, 16) on held-out spelling-variant pairs and observed insertions.
- **Teacher-variant recovery** on the filtered teacher set.
- **Observed-pair recall** on detect, both insertion directions.
- **Precision on hard negatives:** regional spellings that are both legit packages or domains
  (`colour` / `color` libraries exist in several registries), and dictionary words that a brand
  respelled but that are in wide independent use.
- Gold-set cases: `colour`, `programme`, `travell`, `tumbler` for `tumblr`, `gnome` / `nome`.

## Limits and open questions

- Regional variants (`colour`) are often legitimate and very common; the intent head needs registry
  context to tell a fork from a squat. Should regional variants be a separate kind?
- G2P reliability on coined brand names, as for [gr](gr.md).
- Is "one insertion site per rewrite" the right constraint? Two-site cases (`colorful` →
  `colourfull`) exist but compound the false-positive risk.
- A per-language inventory of silent letters would let a **D** pre-filter run before the network;
  derive it from WikiPron alignments.

## See also

- [README.md](README.md): the index, modes and kind head.
- [gr](gr.md): replacement counterpart and the narrowing of the teacher.
- [hs](hs.md): the `phonetic/<lang>` network in full.
- [../networks.md](../networks.md), [../kernel.md](../kernel.md), [../data.md](../data.md),
  [../detection.md](../detection.md).
