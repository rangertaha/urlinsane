# gi — Grapheme Insertion

## Summary

- **Family:** Orthography & sound.
- **Mode:** Open.
- **Rust kinds:** two.
  - `phonetic.grapheme_insert`: graphemes added without changing the sound. Intent prior accidental.
  - `edit.letter_insert`: any letter of the language's alphabet inserted at any position. Intent
    prior mixed.
- **Classes:** all word-bearing classes: `Domain`, `Package`, `Repository`, `ContainerImage`,
  `Username`, `Email`, and brand and organisation names (class `Unclassed`).
- **Network:** leaf level, both directions, `_multi` fallback. `phonetic.grapheme_insert` goes to
  the `phonetic/<lang>` expert; `edit.letter_insert` goes to the
  `misspelling/<lang>` expert at low weight.
## What it captures

**Sound-preserving insertion** (`phonetic.grapheme_insert`): a silent letter (`nome` → `gnome`,
`rite` → `write`), a doubled consonant (`travel` → `travell`, `bitly` → `bittly`), a regional or
archaic spelling (`color` → `colour`, `program` → `programme`, `shop` → `shoppe`), or a restored
vowel in a vowel-dropped brand (`tumblr` → `tumbler`, `flickr` → `flicker`). Spoken aloud the
variant is the target; read quickly it is the target with one letter of noise. Brands that drop
letters on purpose make the restored form the dangerous one: users who type the dictionary word land
on the squat.

**Any-letter insertion** (`edit.letter_insert`): the rest of what the Go teacher emits.
`internal/plugins/variant/gi` inserts every letter of `datasets/languages/<lang>/grapheme.lst` (the
alphabet) at every position: `ab` → `aab`, `cab`, `abc`, ... Most of it changes the sound and
overlaps [aci](aci.md) and [cr](cr.md), but non-adjacent insertions (`googxle`) are still
registrable names. Its own low-weight kind keeps the Go tool's breadth.

The teacher's pairs are split by a **phonetic round-trip check**: identical phonemes after G2P is
`phonetic.grapheme_insert`, anything else is `edit.letter_insert`.

## Walkthrough

**Go test case.** From `internal/plugins/variant/gi/gi_test.go`:

```go
// a grapheme of the language inserted at each gap.
func TestGeneratesKnownVariants(t *testing.T) {
	got := gi.Spec(varianttest.Langs()).Gen("ab")
	want := []string{"aab", "cab", "abc"}
	...
```

`varianttest.Langs()` is one fixture language, `xx`, whose "graphemes" are `a b c`, so Go inserts
each of them at each gap. The check is a subset (`varianttest.Missing`). The other tests state rules
Rust keeps: never return the input, no duplicates, empty input gives nothing.

**Parse.** The test input, and a realistic `Domain`:

```
ab                       tumblr.com
NAME                     HOST (Domain)
└─ CORE_PHRASE           └─ REGISTRABLE
   └─ CORE  ab              ├─ LABEL
                            │  └─ CORE  tumblr
                            └─ SUFFIX
                               └─ TLD  com
```

**Typo direction, both kinds.** `aab`, `cab` and `abc` change the sound of `ab`, so the round-trip
check makes them `edit.letter_insert` targets. For the realistic name (illustrative):

```
<typo> <phonetic.grapheme_insert> tumblr  →  tumbler −0.5 · tumblir −2.8  (sound kept)
<typo> <edit.letter_insert> tumblr        →  tumbllr −3.9 · tuumblr −4.2 · tumblrr −4.4
```

The teacher inserts every letter at every gap uniformly; the phonetic expert finds the one insertion
that restores the spoken form, and the letter kind covers the rest at low weight.

**Correction direction.** `<correct> cab` → `<edit.letter_insert> ab`, undoing a Go `want`. On
detect, `tumbler.com` decodes (G2P → `/ˈtʌmblər/` → P2G through the protected-name trie) to
`<phonetic.grapheme_insert> tumblr.com`: the intended spelling is the shorter one, because that is
the protected name.

**Detect** (illustrative):

```
candidate  tumbler.com
target     tumblr.com
kind       phonetic.grapheme_insert
tree diff  edit leaf CORE "tumblr": insert "e" at 5  (aligned to /ə/, phonemes equal)
log-prob   correct −0.3 · forward −0.5
intent     0.35 (accidental prior; a dictionary word is also often legit, see hard negatives)
```

## The network

**`phonetic.grapheme_insert` lives in `phonetic/<lang>`**, for the reason given in [gr](gr.md): a
good insertion leaves the phoneme sequence unchanged. Silent letters are invisible to an
orthographic model but explicit in a G2P alignment, where they align to no phoneme. The network is
the G2P / P2G pair described in [hs](hs.md).

- **Typo direction** (`<typo>`, `<phonetic.grapheme_insert>`): G2P maps the span `[B, L]` to
  phonemes and alignment `[B, L, P]`; P2G **samples alternate spellings**, teacher-forced on the
  source graphemes, and at one aligned boundary may emit extra graphemes that align to the empty
  phoneme. Output: N rewrites with log-probs `[B, N]`, default N = 16.
- **Correction direction** (`<correct>`): G2P decodes the observed spelling to phonemes, P2G decodes
  them back to the likely intended spelling, kind token first: `travell` → `/ˈtrævəl/` →
  `<phonetic.grapheme_insert> travel`. Note that the intended spelling may be the *shorter* one
  (`tumbler` → `tumblr` when `tumblr` is protected): on detect the P2G beam walks the protected-name
  trie, so it recovers whichever spelling is protected.
- **Context fields that matter:** `language` (`colour` is British English, `programme` British and
  French-influenced), `script`. Regional variants (en-GB / en-US) are a language tag, not a separate
  model, unless the data shows they need one.

`(phonetic, lang)` resolves to `models/algo/phonetic/<lang>` or `models/algo/phonetic/_multi`.

**`edit.letter_insert` is generated by the `misspelling/<lang>` expert**, to which the class
editor's kind token routes the leaf edit. It covers arbitrary letters and runs with
`<edit.letter_insert>` in both directions: in the typo direction it
copies the span and inserts one alphabet letter (the `grapheme` relation as a charset mask); in the
correction direction it emits the kind token, then the intended name. Trained at low weight.

## Lexicon

What this kind reads from and adds to the [lexicon](../lexicon.md), always through the class's
view ([scoped by class](../lexicon.md#scoped-by-class)):

- **Gazetteer roles read:** `WORD` per language and the alphabet; `CORE`.
- **Slot:** Open; `phonetic/<lang>` for the sound-preserving kind, the alphabet mask for `edit.letter_insert`.
- **Existence check:** against the class's existence role ([existence by class](../lexicon.md#existence-by-class)); a correction to a name that does not exist is discarded.
- **Facts used:** Word frequency per language.
- **Adds back:** Confirmed squats as existence entries.

## Training data

- **Pronunciation lexicon:** WikiPron `(word, IPA)` per language, shared with [gr](gr.md),
  [hs](hs.md), [xhs](xhs.md). Silent letters come out of its alignments.
- **Spelling-variant pairs:** regional variants (`color` / `colour`) from Wiktionary "alternative
  spelling" links, both directions, weight 1.0.
- **L0 teacher:** `rust/corpus/gi/<lang>/<class>.jsonl`, split by the round-trip check:
  sound-preserving pairs train `phonetic.grapheme_insert` (weight 0.3), the rest
  `edit.letter_insert` (weight 0.1). Each pair serves both directions.
- **L0b observed:** mined `typo → fix` pairs whose alignment is one sound-keeping insertion, plus
  vowel-dropped brand / dictionary-word pairs from registries. Correction data natively, weight 1.0.
- **Negatives:** real words map to themselves in the correction direction.

## In the DAG

Generate path: **D** canonicalise → **D** split → **NN** tokenize and tag
([tokenizer](../tokenizer.md)) → **NN** structure permute (selects leaves) → **D** resolve
`(phonetic, lang)` → on each selected leaf: **NN** G2P → **NN** P2G sample, `<typo>`
`<phonetic.grapheme_insert>` → **NN** G2P round trip, **D** keep identical phonemes; in parallel,
**NN** class editor → `misspelling/<lang>`, `<typo>` `<edit.letter_insert>` → **D** reassemble →
**D** merge → **D** dedupe, registry-identity filter → **D** existence check ([lexicon](../lexicon.md): registered or unregistered) → **NN** intent head → **D** emit.

Detect path: **D** canonicalise → **D** split → **NN** tokenize and tag → **NN** G2P on the observed
name → **NN** P2G, `<correct>`, beam over the protected-name trie → **NN** class editor → `misspelling/<lang>`,
`<correct>`, same trie → **NN** backstop (ANN retrieval) → **NN** forward check in the typo direction
→ **D** tree diff → **NN** intent head → **D** score / merge → **D** apply-policy → **D** emit.

## Detection

The phonetic correction beam turns `tumbler` into `(tumblr, phonetic.grapheme_insert, log-prob)` and
`colour-picker` into `(color-picker, ...)`; the `misspelling/<lang>` expert turns `googxle` into `(google,
edit.letter_insert, ...)`. ANN retrieval is the backstop; there is no exact key. The forward check
scores the pair from the target side.

Evidence: target, inserted (or dropped) graphemes and position, both IPA strings and the
empty-phoneme alignment (phonetic kind), correction and forward log-probs, language, resolved model
id. The evidence cites the matching [pattern](../networks.md#the-core-types) when one exists (`r → er` at a word end, character level).

## Evaluation

- **Typo hit-rate@N** (N = 5, 16) on held-out spelling-variant pairs and observed insertions.
- **Teacher-variant recovery** per kind, on its half of the split; coverage at large N for
  `edit.letter_insert`.
- **Correction top-1 / top-5** on observed pairs and on known squats (both the inserted and the
  dropped-letter direction) against the protected trie, with the right kind token.
- **Beam vs backstop recall.**
- **Precision on hard negatives:** regional spellings that are both legit packages or domains
  (`colour` / `color` libraries exist in several registries), and dictionary words a brand respelled
  that are in wide independent use.
- Gold-set cases: `colour`, `programme`, `travell`, `tumbler` for `tumblr`, `gnome` / `nome`.

## Limits and open questions

- Regional variants (`colour`) are often legitimate and very common; the intent head needs registry
  context to tell a fork from a squat. Should regional variants be a separate kind?
- G2P reliability on coined brand names, as for [gr](gr.md); it also decides the teacher split.
- One insertion site per rewrite: two-site cases (`colorful` → `colourfull`) exist but compound the
  false-positive risk.
- A per-language inventory of silent letters, derived from WikiPron alignments, would help both the
  split and the P2G boundary choice.

## See also

- [README.md](README.md): the index, directions, modes and the gr / gi split decision.
- [gr](gr.md): the replacement counterpart.
- [hs](hs.md): the `phonetic/<lang>` network in full.
- [../networks.md](../networks.md), [../kernel.md](../kernel.md), [../data.md](../data.md),
  [../detection.md](../detection.md).
