# xhs — Cross-language Homophone

## Summary

- **Family:** Orthography & sound.
- **Mode:** Open.
- **Rust kind:** `phonetic.cross_language`.
- **Intent prior:** accidental-leaning.
- **Classes:** `Domain` and brand and organisation names (class `Unclassed`) first: international brands and spoken names. Then `Package`,
  `Repository`, `Username`.
- **Network:** two `phonetic/<lang>` experts chained (G2P in language A, P2G in language B),
  leaf level, both directions, `_multi` fallback.
## What it captures

A name coined in one language, respelled the way a speaker of another language would write what they
hear: `youtube` (en) → `yutup` (tr), `boutique` (fr) → `boetiek` (nl) / `butik` (sv, tr), `bouzouki`
→ `buzuki` / `busuki`, `philosophie` → `filosofi` / `filosofie`, `quarta` → `cuarta`, `acht` (de)
→ `aagt` (nl). The victims are speakers of language B who heard a name coined in language A and type
it with B's spelling rules. Attackers target them because B-speakers are a large, under-protected
audience: the brand registers its own spelling and perhaps a few English typos, never the Turkish or
Dutch respelling. The X-squatter study (Valentim et al., ACM TOPS 2024) found such candidates carry
TLS certificates about twice as often as other squat types.

The Go teacher (`internal/plugins/variant/xhs`) swaps words with members of their group in
`datasets/phonetics/homophone.lst`: 7,648 groups derived from WikiPron by grouping spellings from
two or more of 15 languages under one IPA string. The shipped list keeps only the spellings, though
the derivation script (`scripts/crosshomophones.py`) knows each spelling's languages and the IPA
key.

## Walkthrough

**Go test case.** From `internal/plugins/variant/xhs/xhs_test.go`:

```go
// one sound spelled the way another language writes it.
func TestGeneratesKnownVariants(t *testing.T) {
	got := xhs.Spec([][]string{{"foo", "phoo"}}).Gen("foo")
	want := []string{"phoo"}
	...
```

This test passes its own group `{foo, phoo}` instead of a fixture language: the Go algorithm takes
the cross-language groups directly and knows no languages. The check is a subset
(`varianttest.Missing`). The other tests state rules Rust keeps: never return the input, no
duplicates, empty input gives nothing.

**Parse.** The test input, and a realistic `Domain`:

```
foo                      youtube.com
NAME                     HOST (Domain)
└─ CORE_PHRASE           └─ REGISTRABLE
   └─ CORE  foo             ├─ LABEL
                            │  └─ CORE  youtube   (language en)
                            └─ SUFFIX
                               └─ TLD  com
```

**Typo direction.** An untagged group like `{foo, phoo}` trains nothing cross-language until the
tagged sibling file names each spelling's language; Go's output is still kept as a weight-0.3
teacher target. For the realistic name, A = en, and the B set comes from `Context` (illustrative,
B = tr, nl):

```
<typo> <phonetic.cross_language> youtube  A=en /jutub/
  B=tr  →  yutub  −0.7 · yutup  −1.1      B=nl  →  joetoeb  −1.9
```

The teacher only knows listed groups; the chain produces the respelling any B speaker would write.

**Correction direction.** `<correct> phoo` → `<phonetic.cross_language> foo`, undoing the Go `want`
(with untagged languages, as the `_multi` case). On detect, `yutup.com` decodes (G2P in tr →
`/jutup/` → reverse substitution → P2G in en through the protected-name trie) to
`<phonetic.cross_language> youtube.com`, with B = tr reported.

**Detect** (illustrative):

```
candidate  yutup.com
target     youtube.com
kind       phonetic.cross_language   (A = en, B = tr)
tree diff  replace leaf CORE "youtube" → "yutup"  (IPA /jutub/ ~ /jutup/, b → p final devoicing)
log-prob   correct −1.0 · forward −1.1
intent     0.45 (accidental-leaning prior)
```

## The network

No new network. `xhs` **chains two languages' `phonetic/<lang>` models** through the shared IPA
space (see [hs](hs.md)). The span is a `WORD` or `CORE` token from the [tokenizer](../tokenizer.md).

**Typo direction** (`<typo>`, `<phonetic.cross_language>`), A → B:

1. **G2P in A:** `phonetic/A` maps the target span `[B, L]` → phonemes `[B, P]`.
2. **Phoneme substitution (A, B):** a small learned matrix `[V_ipa, V_ipa]` models how a B speaker
   hears A's phonemes (`/θ/` → `/t/` or `/s/`). Initialised from articulatory features, fine-tuned
   on cross-language groups; weights live with B's model.
3. **P2G in B:** `phonetic/B` **samples alternate spellings** under B's rules → N spellings with
   log-probs `[B, N]`, default N = 16 per B.
4. **Round trip:** G2P in B on each spelling; keep those within phoneme distance 1.

**Correction direction** (`<correct>`), B → A: G2P in B decodes the observed spelling to phonemes,
the substitution matrix is applied in reverse, and P2G in A decodes the likely intended spelling,
kind token first: `yutup` → `/jutup/` → `<phonetic.cross_language> youtube`. The B that best
explains the observed spelling is reported. On detect, P2G in A walks the protected-name trie.

**Context fields that matter:** `language` gives A (from the target's L1 `name` row or the
tokenizer's language id). The B set comes from `Context` (registry locale, ccTLD, the audience a
scenario declares) or, when absent, the top-k B by a prior over language pairs (default k = 5); in
the correction direction, from the observed name's script and the same prior. `script`: B's script
is the output script, so `youtube` → `ютуб` (ru) is only kept when the class admits it.

Both ends resolve independently: `(phonetic, A)` and `(phonetic, B)` each go to `<lang>` or
`_multi`. Chaining two `_multi` models is allowed but flagged in evidence as low-confidence.

## Lexicon

What this kind reads from and adds to the [lexicon](../lexicon.md), always through the class's
view ([scoped by class](../lexicon.md#scoped-by-class)):

- **Gazetteer roles read:** `WORD` in both languages; `CORE`.
- **Slot:** Open; the chained `phonetic/<lang>` experts generate, and the output should be plausible in language B.
- **Existence check:** against the class's existence role ([existence by class](../lexicon.md#existence-by-class)); a correction to a name that does not exist is discarded.
- **Facts used:** Speaker population per language, for ranking which B to try.
- **Adds back:** Confirmed cross-language spellings as `WORD` entries tagged with their language.

## Training data

- **Pronunciation lexicon:** WikiPron per language, shared with [hs](hs.md). Trains every G2P / P2G.
- **Cross-language groups, tagged:** under the dataset decision, `datasets/phonetics/homophone`
  gains a per-spelling language and IPA tag. `scripts/crosshomophones.py` already computes both; it
  writes them to a tagged sibling of `homophone.lst` in the same run, and `homophone.lst` itself is
  unchanged, so the Go `xhs` output and the shipped database hashes stay the same. WikiPron's
  licence is checked before the re-derivation ships. Each tagged group gives directed `(A spelling →
  B spelling)` pairs: typo examples for P2G in B and the substitution matrix, and flipped,
  correction examples for P2G in A. Weight 1.0.
- **L0 teacher:** `rust/corpus/xhs/_multi/<class>.jsonl`. Weight 0.3, both directions, for class
  conditioning.
- **L0b observed:** registered domains that respell a brand in another language's rules, found by
  running the correction direction over zone data; positives only after review.
- **Negatives:** same-sound spellings in B that are real B words with unrelated meaning and heavy
  independent use, for the intent head.

## In the DAG

Generate path: **D** canonicalise → **D** split → **NN** tokenize and tag → **NN** structure permute
(selects `WORD` / `CORE` leaves) → **D** resolve A and the B set → **D** resolve `(phonetic, A)` and
each `(phonetic, B)` → on each selected leaf: **NN** G2P in A → **NN** phoneme substitution (A, B) →
**NN** P2G in B, `<typo>`, fanned out per B → **NN** G2P round trip in B, **D** keep phoneme matches
→ **D** reassemble → **D** merge → **D** dedupe, registry-identity filter → **D** existence check ([lexicon](../lexicon.md):
registered or unregistered) → **NN** intent head → **D** emit.

Detect path: **D** canonicalise → **D** split → **NN** tokenize and tag → **D** candidate B set →
**NN** G2P in each B → **NN** reverse substitution → **NN** P2G in A, `<correct>`, beam over the
protected-name trie → **NN** backstop (ANN retrieval) → **NN** forward check A → B, `<typo>` → **D** tree diff → **NN** intent head → **D** score / merge → **D** apply-policy → **D** emit.

## Detection

Cross-language pairs often have large edit distance (`boutique` / `boetiek`, distance 4), which is
why correction goes through phonemes rather than letters. A pair that is a same-language homophone
is labelled [hs](hs.md); `phonetic.cross_language` is emitted only when the best explanation needs a
second language. The backstop is ANN retrieval over the confusability embedding, trained with
phonetic edges. The forward check scores the observed spelling as a B respelling of the target.

Evidence: target, A, the B that explains it, both IPA strings, the phoneme substitutions used, the
token's role, correction and forward log-probs, both resolved model ids. The evidence cites the matching [pattern](../networks.md#the-core-types) when one exists (`ou → oe`, Dutch respelling of French, character level).

## Evaluation

- **Typo hit-rate@N** (N = 5, 16 per B) on held-out tagged groups, split by group.
- **Teacher-variant recovery** on test-split names of the teacher's list swaps.
- **Correction top-1 / top-5** on held-out groups (B spelling → A spelling) and on known
  cross-language squats against the protected trie, with the correct B named.
- **Beam vs backstop recall.**
- **Precision on hard negatives:** loanwords legitimate in both languages (`hotel`, `taxi`), and
  local businesses using their own language's spelling of a common word.
- Gold-set cases: `yutup` for `youtube`, `boetiek` / `butik` for `boutique`, `buzuki` for
  `bouzouki`.

## Limits and open questions

- Choosing B without audience context: k candidate languages multiply the output. Registry locale
  statistics, ccTLD, or speaker population as the prior?
- WikiPron covers 15 languages in the existing derivation; P2G in a low-resource B falls back to
  `_multi`, where spelling conventions are weakest exactly where they matter.
- Transliteration into another script (`youtube` → `ютуб`) belongs to the transliteration
  channel (`translit/<from>-<to>`, [coverage.md](../coverage.md#new-channels)); `xhs` keeps the
  script. A spoken name typed by a B-speaker through dictation is the voice channel
  (`voice/<lang>`), not `xhs`.
- Licence of WikiPron (CC BY-SA) for embedded weights, as in [hs](hs.md).

## See also

- [README.md](README.md): the index, directions, modes and dataset decisions.
- [hs](hs.md): the `phonetic/<lang>` G2P / P2G pair this page chains.
- [../lexicon.md](../lexicon.md): known tokens per role, existence checks.
- [../tokenizer.md](../tokenizer.md): word tokens and language id.
- [../networks.md](../networks.md): cross-language homophones by chaining two languages.
- [../kernel.md](../kernel.md), [../data.md](../data.md), [../detection.md](../detection.md).
