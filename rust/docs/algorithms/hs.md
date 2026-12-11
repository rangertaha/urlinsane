# hs — Homophone Substitution

## Summary

- **Family:** Orthography & sound.
- **Mode:** Open.
- **Rust kind:** `phonetic.homophone`.
- **Intent prior:** accidental-leaning.
- **Classes:** all word-bearing classes; strongest for `Domain` and for brand and organisation names (class `Unclassed`): names that are spoken,
  advertised on radio and podcasts, or dictated. Useful for `Package` and `Repository` names built
  from dictionary words.
- **Network:** lexical expert `phonetic/<lang>` (a G2P / P2G pair), leaf level, both directions,
  `_multi` fallback.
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
`arobase @`), spoken forms of separators rather than homophones.

## Walkthrough

**Go test case.** From `internal/plugins/variant/hs/hs_test.go`:

```go
// a word replaced by one that sounds like it.
func TestGeneratesKnownVariants(t *testing.T) {
	got := hs.Spec(varianttest.Langs()).Gen("to")
	want := []string{"two", "too"}
	...
```

`varianttest.Langs()` is one fixture language, `xx`, whose only homophone group is `{to, two, too}`.
The check is a subset (`varianttest.Missing`). The other tests state rules Rust keeps: never return
the input, no duplicates, empty input gives nothing.

**Parse.** The test input, and a realistic `Domain`:

```
to                       cruiseline.com
NAME                     HOST (Domain)
└─ CORE                  └─ REGISTRABLE
   └─ WORD  to              ├─ LABEL
                            │  └─ CORE
                            │     ├─ WORD  cruise
                            │     └─ WORD  line   ─compound(none)→ cruise
                            └─ SUFFIX
                               └─ TLD  com
```

**Typo direction.** G2P maps `to` to `/tu/`; P2G samples other spellings of `/tu/`, and `two` and
`too` are training targets from the Go pair (and the lexicon has them too). For the realistic name,
the structure model selects the `WORD` leaf `cruise` (illustrative):

```
<typo> <phonetic.homophone> cruise   →  crews  −0.8 · cruse  −2.1 · crewes  −3.5   (all /kruz/)
```

`crews` is three edits from `cruise`; the teacher finds it only if a list groups them, while P2G
finds it from the sound.

**Correction direction.** `<correct> too` → `<phonetic.homophone> to`, undoing a Go `want`. On
detect, `crewsline.com` decodes (G2P → `/kruzlaɪn/` → P2G through the protected-name trie) to
`<phonetic.homophone> cruiseline.com`.

**Detect** (illustrative):

```
candidate  crewsline.com
target     cruiseline.com
kind       phonetic.homophone
tree diff  replace leaf WORD "cruise" → "crews"  (IPA /kruz/ both)
log-prob   correct −0.6 · forward −0.8
intent     0.4 (accidental-leaning prior)
```

## The network

A leaf-level edit of the class editor, routed by `<phonetic.homophone>` to the **`phonetic/<lang>`
lexical expert**. That expert is a pair of small editors (encoder–decoders) sharing one IPA phoneme
vocabulary across all languages:

- **G2P:** graphemes → phonemes. Span chars `[B, L]` (L ≤ 64) + `Context` `[B, d_ctx]` → phoneme
  logits `[B, P, V_ipa]` (P ≤ 64, V_ipa ≈ 160, stress, length and syllable marks stripped) and a
  monotonic alignment `[B, L, P]`. Encoder d = 256, 4 layers.
- **P2G:** phonemes → graphemes in the same language. `[B, P]` + direction token + `Context` → N
  spellings with log-probs `[B, N]`, default N = 32.

The span is one `WORD` or `CORE` token from the shared [tokenizer](../tokenizer.md); in unseparated
names (`peakdesign`) the tagger supplies the word boundary G2P needs.

**Typo direction** (`<typo>`, `<phonetic.homophone>`): G2P(target word) → phonemes → P2G **samples
alternate spellings** of the whole word → keep spellings ≠ target whose G2P maps back to the same
phonemes (cycle consistency). `cruise` → `/kruz/` → `crews`, `cruse`. No list lookup at run time.

**Correction direction** (`<correct>`): G2P decodes the observed word to phonemes, P2G decodes them
back to the likely intended spelling, kind token first: `crews` → `/kruz/` → `<phonetic.homophone>
cruise`. On detect, the P2G beam is constrained to the protected-name trie, so it can only land on a
protected spelling of that sound. The same pair serves [gr](gr.md) and [gi](gi.md) (sub-word edits)
and, chained across languages, [xhs](xhs.md); the kind token says which.

- **Context fields that matter:** `language` above all (it picks the model; the same letters sound
  different in each language); `script`; `ecosystem` lightly.

`(phonetic, lang)` resolves to `models/algo/phonetic/<lang>` or `models/algo/phonetic/_multi`, which
takes a language tag token and is weaker on P2G (spelling conventions are language-specific) than on
G2P.

Symbol words (`dot` ↔ `.`) are a closed table, not a sound model. The class editor handles them at
the structure level, as a same-role substitution decoded through a small trie built from the L1
`homophone` rows that map to a symbol, and labels them `phonetic.homophone` with a `symbol` flag.

## Lexicon

What this kind reads from and adds to the [lexicon](../lexicon.md), always through the class's
view ([scoped by class](../lexicon.md#scoped-by-class)):

- **Gazetteer roles read:** `WORD` per language, to find the word being swapped; `CORE`.
- **Slot:** Open; `phonetic/<lang>` generates. A homophone must decode to an existing `WORD` in the language.
- **Existence check:** against the class's existence role ([existence by class](../lexicon.md#existence-by-class)); a correction to a name that does not exist is discarded.
- **Facts used:** Word frequency per language.
- **Adds back:** New homophone pairs confirmed by agents, as `WORD` entries with a homophone relation.

## Training data

- **Pronunciation dictionary:** WikiPron per-language `(word, IPA)` from Wiktionary (CC BY-SA), the
  same source `datasets/phonetics/homophone.lst` was derived from. Trains G2P and P2G. CMUdict (en)
  and Lexique (fr) are candidates where WikiPron is thin; each licence is checked before import.
- **Homophone lists:** `datasets/languages/<lang>/homophone.lst` groups. Every ordered pair of
  members is a typo example and, flipped, a correction example. Weight 1.0.
- **Lexicon-derived homophones:** every set of lexicon words sharing one IPA string is a group; this
  multiplies the curated lists by one to two orders of magnitude.
- **L0 teacher:** `rust/corpus/hs/<lang>/<class>.jsonl`, the list swaps embedded in class names.
  Weight 0.5, both directions; mainly class conditioning.
- **L0b observed:** mined `typo → fix` pairs whose alignment is a whole-word homophone swap
  (`there` / `their` edits in revision histories). Correction data natively.
- **Negatives:** near-homophones (minimal pairs: `ship` / `sheep`) are trained as non-homophones in
  both directions, so the decoder does not call every rhyme a homophone.

## In the DAG

Generate path: **D** canonicalise → **D** split → **NN** tokenize and tag → **NN** structure permute
(selects `WORD` / `CORE` leaves) → **D** resolve `(phonetic, lang)` → on each selected leaf: **NN**
G2P → **NN** P2G sample, `<typo>` `<phonetic.homophone>` → **NN** G2P round trip, **D** keep exact
phoneme matches; in parallel, **NN** class editor, symbol-word substitution → **D** reassemble →
**D** merge → **D** dedupe, registry-identity filter → **D** existence check ([lexicon](../lexicon.md): registered or unregistered) → **NN** intent head → **D** emit.

Detect path: **D** canonicalise → **D** split → **NN** tokenize and tag → **NN** G2P on each word
token → **NN** P2G, `<correct>`, beam over the protected-name trie → **NN** backstop (ANN retrieval)
→ **NN** forward check, `<typo>` → **D** tree diff → **NN** intent head → **D** score / merge → **D** apply-policy →
**D** emit.

## Detection

The correction beam turns `crewsline` into `(cruiseline, phonetic.homophone, log-prob)`. That
matters because homophones are often far apart in edit distance (`crews` / `cruise`, distance 3): an
edit-distance prefilter would miss them, but correction goes through the sound. The backstop is ANN
retrieval over the confusability embedding, which is trained with phonetic edges for the same
reason. The forward check scores `P(observed | target, phonetic.homophone)`.

Evidence: target, replaced word pair and the token's role, the shared IPA string, correction and
forward log-probs, language, resolved model id. The evidence cites the matching [pattern](../networks.md#the-core-types) when one exists (`cruise → crews`, token level).

## Evaluation

- **Typo hit-rate@N** (N = 10, 32): share of held-out group members recovered from another member.
  Split by group, so test groups are unseen.
- **Teacher-variant recovery** of the list swaps on test-split names.
- **Correction top-1 / top-5** on held-out homophone pairs, including high-edit-distance ones, open
  and against the protected trie; kind token `phonetic.homophone`.
- **Beam vs backstop recall**, with the distance-3+ pairs reported separately.
- **Precision on hard negatives:** minimal pairs and rhymes, and real distinct names that are
  homophones and both legit (`sun` / `son` libraries, `pole` / `poll` products).
- Gold-set cases: `meat` for `meet`, `crews` for `cruise`, `peek` for `peak`, `dot` for `.`.

## Limits and open questions

- Is CC BY-SA compatible with shipping trained weights embedded in the binary? Needs a licence
  decision before the lexicon import.
- G2P is trained on dictionary words; names are compounds and coinages. Tokenizer errors
  (`peakdesign` split as `pea-kdesign`) propagate.
- Accent and dialect: `cot` / `caught` are homophones for some English speakers and not others. A
  dialect tag in `Context` is possible but has no data yet.
- Mis-hearing through speech-to-text (`pie torch` → `pytorch`) is the voice channel's
  `voice/<lang>` expert ([coverage.md](../coverage.md#new-channels)). `hs` owns whole-word swaps within
  a homophone group; a voice kind owns what a dictation engine writes. Correction emits both.
- Do symbol words belong here or in the token-structure family ([sep](sep.md))?
- Japanese and Chinese homophony is between characters with the same reading; does char-level P2G
  handle logographic output, or is a reading-to-character table needed?

## See also

- [README.md](README.md): the index, directions and modes.
- [xhs](xhs.md): the same pair chained across two languages.
- [gr](gr.md), [gi](gi.md): sub-word sound-preserving edits on the same network.
- [../lexicon.md](../lexicon.md): known tokens per role, existence checks.
- [../tokenizer.md](../tokenizer.md): the word tokens this kind acts on.
- [../networks.md](../networks.md), [../kernel.md](../kernel.md), [../data.md](../data.md),
  [../detection.md](../detection.md).
