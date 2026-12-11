# xhs — Cross-language Homophone

## Summary

- **Family:** Orthography & sound.
- **Mode:** Learned.
- **Rust kind:** `phonetic.cross_language`.
- **Intent prior:** accidental-leaning.
- **Classes:** `Domain` and `Entity` first (international brands, spoken names), then `Package`,
  `Repository`, `Username`.

## What it captures

A name coined in one language, respelled the way a speaker of another language would write what they
hear: `youtube` (en) → `yutup` (tr), `boutique` (fr) → `boetiek` (nl) / `butik` (sv, tr), `bouzouki`
→ `buzuki` / `busuki`, `philosophie` → `filosofi` / `filosofie`, `quarta` → `cuarta`, `acht` (de)
→ `aagt` (nl). The victims are speakers of language B who heard a name coined in language A and type
it with B's spelling rules. Attackers target them because B-speakers are a large, under-protected
audience: the brand registers its own spelling and perhaps a few English typos, never the Turkish or
Dutch respelling. The X-squatter study (Valentim et al., ACM TOPS 2024) found such candidates carry
TLS certificates about twice as often as other squat types.

The Go teacher (`internal/plugins/variant/xhs`) swaps words in a name with members of their group in
`datasets/phonetics/homophone.lst`: 7,670 groups derived from WikiPron by grouping spellings from
two or more of 15 languages under one IPA string (stress, length and syllable marks stripped). The
shipped list keeps only the spellings; the derivation script (`scripts/crosshomophones.py`) knows
each spelling's language and the IPA key but does not write them out.

## The network

No new network. `xhs` **chains two languages' `phonetic/<lang>` models** through the shared IPA
phoneme space (see [hs](hs.md)):

1. **G2P in language A:** `phonetic/A` encodes the target span `[B, L]` → phonemes `[B, P]` (IPA,
   same normalisation as the dataset: no stress, length or syllable marks).
2. **P2G in language B:** `phonetic/B` decodes those phonemes with kind token
   `<phonetic.cross_language>` → N spellings with log-probs `[B, N]`, default N = 16 per B.
3. **Round trip:** G2P in B on each spelling; keep those that return the same phonemes (or within
   phoneme distance 1, since B may lack one of A's phonemes and the B speaker substitutes the
   nearest: `/θ/` → `/t/` or `/s/`).

A small learned **phoneme-substitution matrix** per `(A, B)` pair, `[V_ipa, V_ipa]`, sits between
steps 1 and 2 and models that nearest-phoneme substitution; it is initialised from articulatory
features and fine-tuned on cross-language groups. Weights live with B's model as
`models/algo/phonetic/<B>` (the P2G side owns the adaptation).

**Context fields that matter:** `language` gives A (the name's language, from the target's L1 `name`
row or a language-id operator). The B set is the decision: from `Context` (registry locale, ccTLD,
the audience a scenario declares) or, when absent, the top-k B by a prior over language pairs
(default k = 5). `script`: B's script is the output script, so `youtube` → `ютуб` (ru) is possible
but is only kept when the class admits that script.

Both ends resolve independently: `(phonetic, A)` and `(phonetic, B)` each go to `<lang>` or `_multi`.
Chaining two `_multi` models is allowed but flagged in evidence as low-confidence.

## Training data

- **Pronunciation lexicon:** WikiPron per language, shared with [hs](hs.md). Trains every G2P / P2G.
- **Cross-language groups:** `datasets/phonetics/homophone.lst`, re-derived with each member's
  language and IPA kept (an additive change to the derivation script's output, or a parallel file).
  Each group gives directed `(A spelling → B spelling)` training pairs for the substitution matrix
  and for P2G in B with the kind token. Weight 1.0.
- **L0 teacher:** `rust/corpus/xhs/_multi/<class>.jsonl` (the teacher has no per-language key; it
  belongs under `_multi`). Weight 0.3, for class conditioning.
- **L0b observed:** registered domains that respell an existing brand in another language's rules,
  found by running this chain in reverse over zone data; positives only after review.
- **Negatives:** same-sound spellings in B that are real B words with an unrelated meaning and heavy
  independent use (common nouns), for the intent head.

## In the DAG

Generate path: **D** canonicalise → **D** split → **D** resolve A and the B set → **D** resolve
`(phonetic, A)` and each `(phonetic, B)` → **NN** G2P in A → **NN** phoneme substitution (A, B) →
**NN** P2G in B, fanned out per B → **NN** G2P round trip in B → **D** keep phoneme matches →
**D** splice → **NN** class char LM rank → **D** merge → **D** dedupe → emit.

Detect path: **D** canonicalise → **NN** confusability encoder → **NN** ANN retrieval → **NN**
edit-op tagger → **NN** kind head → **NN** G2P of the target span in A and of the candidate span in
each plausible B → **D** phoneme comparison, best B → **NN** intent head → **D** score / merge →
**D** apply-policy → **D** emit.

## Detection

Cross-language pairs often have large edit distance (`boutique` / `boetiek`, distance 4), so the
confusability encoder, trained with phonetic edges, does the retrieval. The kind head names
`phonetic.cross_language` when the pair is not a same-language homophone but becomes one under some
(A, B). Evidence: target, A, the B that explains it, both IPA strings, the phoneme substitutions used
(`/u/` stays, `/k/` written `k`), P2G log-prob in B, kind probability, both resolved model ids.

## Evaluation

- **Hit-rate@N** (N = 5, 16 per B) on held-out cross-language groups, split by group.
- **Teacher-variant recovery** on test-split names of the teacher's list swaps.
- **Observed-pair recall** on detect, with the correct B named.
- **Precision on hard negatives:** loanwords that are legitimate in both languages (`hotel`,
  `taxi`), and local businesses using their own language's spelling of a common word.
- Gold-set cases: `yutup` for `youtube`, `boetiek` / `butik` for `boutique`, `buzuki` for `bouzouki`.

## Limits and open questions

- The shipped cross-language list drops language and IPA; this design needs them. Re-derive with the
  tags (preferred) or infer them with language id at import?
- Choosing B: without audience context, k candidate languages multiply the output. What is the prior?
  Registry locale statistics, ccTLD, or population of speakers?
- WikiPron covers 15 languages in the existing derivation; P2G in a low-resource B falls back to
  `_multi`, where spelling conventions are weakest exactly where they matter.
- Transliteration into another script (`youtube` → `ютуб`) overlaps [hr](hr.md) and a future
  transliteration kind. Where is the line?
- Licence of WikiPron (CC BY-SA) for embedded weights, as in [hs](hs.md).

## See also

- [README.md](README.md): the index, modes and kind head.
- [hs](hs.md): the `phonetic/<lang>` G2P / P2G pair this page chains.
- [../networks.md](../networks.md): cross-language homophones by chaining two languages.
- [../kernel.md](../kernel.md), [../data.md](../data.md), [../detection.md](../detection.md).
