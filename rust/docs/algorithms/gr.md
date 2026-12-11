# gr — Grapheme Replacement

## Summary

- **Family:** Orthography & sound.
- **Mode:** Open.
- **Rust kinds:** two.
  - `phonetic.grapheme_replace`: a grapheme replaced by another that keeps the sound. Intent prior
    accidental.
  - `edit.letter_replace`: any letter of the language's alphabet at any position. Intent prior
    mixed.
- **Classes:** all word-bearing classes: `Domain`, `Package`, `Repository`, `ContainerImage`,
  `Username`, `Email`, and brand and organisation names (class `Unclassed`).
- **Network:** leaf level, both directions, `_multi` fallback. `phonetic.grapheme_replace` goes to
  the `phonetic/<lang>` expert; `edit.letter_replace` goes to the
  `misspelling/<lang>` expert at low weight.
## What it captures

**Sound-preserving replacement** (`phonetic.grapheme_replace`): a grapheme (a letter or letter group
that writes one sound) replaced by another that writes the same or a nearby sound: `phone` → `fone`,
`photo` → `foto`, `quick` → `kwik`, `back` → `bak`, `city` → `sity`, `light` → `lite`, `Schuh` →
`Shuh` (de), `qualité` → `kalité` (fr). The variant reads aloud as the target, so a user who hears
or half-reads the name accepts it, and brands that already respell (`Lyft`, `Flickr`) make the
pattern look normal.

**Any-letter replacement** (`edit.letter_replace`): the rest of what the Go teacher emits.
`internal/plugins/variant/gr` takes `datasets/languages/<lang>/grapheme.lst`, which is the
language's alphabet one letter per line (en `a`–`z`, ru 41 Cyrillic letters including `ё` and
archaic ones, ja 92 kana), and replaces every position with every letter: `abc` → `bbc`, `cbc`, `aac`, ... Most of these change the sound. They
overlap [acs](acs.md) where the letter is an adjacent key, but a non-adjacent substitution (`google`
→ `goorle`) is still a registrable name, and some attackers pick letters by look or by brand rather
than by keyboard. Keeping it as its own low-weight kind preserves the Go tool's breadth.

The teacher's pairs are split between the two kinds by a **phonetic round-trip check**: G2P on
target and variant; phoneme distance ≤ 1 is `phonetic.grapheme_replace`, the rest is
`edit.letter_replace`.

## Walkthrough

**Go test case.** From `internal/plugins/variant/gr/gr_test.go`:

```go
// each character replaced by another grapheme.
func TestGeneratesKnownVariants(t *testing.T) {
	got := gr.Spec(varianttest.Langs()).Gen("abc")
	want := []string{"bbc", "cbc", "aac"}
	...
```

`varianttest.Langs()` is one fixture language, `xx`, whose "graphemes" are `a b c`, so Go replaces
each position with each of them. The check is a subset (`varianttest.Missing`). The other tests
state rules Rust keeps: never return the input, no duplicates, empty input gives nothing.

**Parse.** The test input, and a realistic `Domain`:

```
abc                      phoneshop.com
NAME                     HOST (Domain)
└─ CORE_PHRASE           └─ REGISTRABLE
   └─ CORE  abc             ├─ LABEL
                            │  └─ CORE
                            │     ├─ WORD  phone
                            │     └─ WORD  shop   ─compound(none)→ phone
                            └─ SUFFIX
                               └─ TLD  com
```

**Typo direction, both kinds.** The round-trip check splits the teacher's pairs. `abc` is not a
word, so `bbc`, `cbc` and `aac` change its sound and become `edit.letter_replace` targets; none is a
`phonetic.grapheme_replace` target. For the realistic name (illustrative):

```
<typo> <phonetic.grapheme_replace> phone  →  fone  −0.7 · phon  −2.2 · foan  −2.9  (/foʊn/ kept)
<typo> <edit.letter_replace> phone        →  phane −4.1 · phine −4.3 · prone −4.6  (low weight)
```

The teacher enumerates all 26 × 5 replacements uniformly; the phonetic expert keeps only those that
sound the same and ranks them, and the letter kind covers the rest at low weight.

**Correction direction.** `<correct> bbc` → `<edit.letter_replace> abc`, undoing a Go `want`. On
detect, `foneshop.com` decodes (G2P → `/foʊnʃɑp/` → P2G through the protected-name trie) to
`<phonetic.grapheme_replace> phoneshop.com`; `phaneshop.com` decodes through the editor to
`<edit.letter_replace> phoneshop.com`.

**Detect** (illustrative):

```
candidate  foneshop.com
target     phoneshop.com
kind       phonetic.grapheme_replace
tree diff  edit leaf WORD "phone": replace "ph" → "f" at 0  (IPA /foʊn/ = /foʊn/)
log-prob   correct −0.4 · forward −0.7
intent     0.3 (accidental prior)
```

## The network

**`phonetic.grapheme_replace` lives in `phonetic/<lang>`.** What makes `fone` a good variant of
`phone` is that both decode to `/foʊn/`: a grapheme ↔ phoneme fact the phonetic model learns from a
pronunciation dictionary. The class editor routes `<phonetic.grapheme_replace>` leaf edits to the
`phonetic/<lang>` lexical expert, the G2P / P2G pair of small editors described in [hs](hs.md),
sharing an IPA vocabulary (V_ipa ≈ 160).

- **Typo direction** (`<typo>`, `<phonetic.grapheme_replace>`): G2P maps the span `[B, L]` to
  phonemes `[B, P]` with a monotonic alignment `[B, L, P]`; P2G then **samples alternate
  spellings**, teacher-forced on every aligned chunk except one, which it rewrites (`ph` ↔ `/f/` →
  `f`). Output: N rewrites with log-probs `[B, N]`, default N = 16.
- **Correction direction** (`<correct>`): G2P decodes the observed spelling to phonemes, and P2G
  decodes those back to the likely intended spelling, emitting the kind token first: `kwik` →
  `/kwɪk/` → `<phonetic.grapheme_replace> quick`. On detect the P2G beam is constrained to the
  protected-name trie.
- **Context fields that matter:** `language` (whose grapheme–phoneme rules apply), `script` (no
  Latin respelling inside a Cyrillic name unless the class allows mixed script).

`(phonetic, lang)` resolves to `models/algo/phonetic/<lang>` or `models/algo/phonetic/_multi`.

**`edit.letter_replace` is generated by the `misspelling/<lang>` expert**, to which the class
editor's kind token routes the leaf edit. That expert covers arbitrary letters (see [networks.md](../networks.md#lexical-experts-l3) and
[co](co.md) for the character-edit family), and runs with `<edit.letter_replace>` in both directions.
In the typo direction the decoder copies the span and replaces one position with a letter from the
language's alphabet (the `grapheme` relation as a charset mask). In the correction direction it
emits the kind token, then the intended name. It is trained at low weight so it does not crowd out
the human-shaped kinds.

## Lexicon

What this kind reads from and adds to the [lexicon](../lexicon.md), always through the class's
view ([scoped by class](../lexicon.md#scoped-by-class)):

- **Gazetteer roles read:** `WORD` per language and the alphabet; `CORE`.
- **Slot:** Open; `phonetic/<lang>` for the sound-preserving kind, the alphabet mask for `edit.letter_replace`.
- **Existence check:** against the class's existence role ([existence by class](../lexicon.md#existence-by-class)); a correction to a name that does not exist is discarded.
- **Facts used:** Word frequency per language.
- **Adds back:** Confirmed squats as existence entries.

## Training data

- **Pronunciation lexicon:** WikiPron `(word, IPA)` per language. Trains G2P and P2G; shared with
  [gi](gi.md), [hs](hs.md), [xhs](xhs.md).
- **L0 teacher:** `rust/corpus/gr/<lang>/<class>.jsonl`, split by the round-trip check. The
  sound-preserving share trains `phonetic.grapheme_replace` at weight 0.3; the rest trains
  `edit.letter_replace` at weight 0.1. Each pair serves both directions (flipped for correction).
- **L0b observed:** mined `typo → fix` pairs whose alignment is a sound-keeping chunk substitution
  (`nite` → `night`), and brand respellings from registries. Correction data natively. Weight 1.0.
  Observed single-letter substitutions that change sound and are not keyboard-adjacent go to
  `edit.letter_replace`.
- **Negatives:** real words in the correction direction map to themselves, so `sent` is not
  "corrected" to `cent`.

## In the DAG

Generate path: **D** canonicalise → **D** split → **NN** tokenize and tag
([tokenizer](../tokenizer.md)) → **NN** structure permute (selects leaves) → **D** resolve
`(phonetic, lang)` → on each selected leaf: **NN** G2P → **NN** P2G sample, `<typo>`
`<phonetic.grapheme_replace>` → **NN** G2P round trip, **D** keep phoneme distance ≤ 1; in parallel,
**NN** class editor → `misspelling/<lang>`, `<typo>` `<edit.letter_replace>` (when the request asks
for that kind or its weight allows) → **D** reassemble → **D** merge → **D** dedupe, registry-identity filter → **D**
existence check ([lexicon](../lexicon.md): registered or unregistered) → **NN** intent head → **D** emit.

Detect path: **D** canonicalise → **D** split → **NN** tokenize and tag → **NN** G2P on the observed
name → **NN** P2G, `<correct>`, beam over the protected-name trie → **NN** class editor → `misspelling/<lang>`,
`<correct>`, same trie (catches `edit.letter_replace`) → **NN** backstop (ANN retrieval) → **NN**
forward check in the typo direction → **D** tree diff → **NN** intent head → **D** score / merge → **D** apply-policy
→ **D** emit.

## Detection

The phonetic correction beam turns `fone-shop` into `(phone-shop, phonetic.grapheme_replace,
log-prob)`; the `misspelling/<lang>` expert turns `goorle` into `(google, edit.letter_replace, log-prob)`. When
both fire on one pair the kind with the higher correction log-prob wins and the other is kept as an
alternative. The backstop is ANN retrieval; there is no exact key for this kind. The forward check
confirms the pair from the target side.

Evidence: target, the grapheme pair and position (`ph → f` at 0), both IPA strings and phoneme
distance (phonetic kind), correction and forward log-probs, language, resolved model id. The evidence cites the matching [pattern](../networks.md#the-core-types) when one exists (`ph → f`, character level).

## Evaluation

- **Typo hit-rate@N** (N = 5, 16) on held-out respellings and observed sound-keeping pairs, per
  kind.
- **Teacher-variant recovery:** `phonetic.grapheme_replace` on the sound-preserving split;
  `edit.letter_replace` on the rest, where the target is coverage at large N, not ranking.
- **Correction top-1 / top-5** on observed pairs and on known respelling squats against the
  protected trie, with the right kind token.
- **Beam vs backstop recall.**
- **Precision on hard negatives:** respelled brands and their dictionary words both legitimately in
  use (`lyft` / `lift`, `flickr` / `flicker`), and real words one sound-keeping swap apart (`sent` /
  `cent`).
- Gold-set cases: `fone`, `foto`, `kwik`, `nite`; `goorle` as `edit.letter_replace`.

## Limits and open questions

- `grapheme.lst` files are alphabets, not grapheme inventories. A per-language list of real
  multi-letter graphemes (`ph`, `ch`, `sch`, `ck`, `qu`) would sharpen the P2G chunks; derive it
  from WikiPron alignments.
- G2P on coined names is unreliable, and a wrong G2P mislabels teacher pairs in the split. How much
  does it hurt?
- The weight of `edit.letter_replace` against [acs](acs.md) and the other edit kinds needs tuning on
  observed data.
- The boundary with [hs](hs.md): one aligned chunk is `gr`, a whole word with its own lexicon entry
  is `hs`.

## See also

- [README.md](README.md): the index, directions, modes and the gr / gi split decision.
- [hs](hs.md): the `phonetic/<lang>` G2P / P2G pair in full.
- [gi](gi.md): the insertion counterpart.
- [vs](vs.md): the orthographic counterpart in `misspelling/<lang>`.
- [../networks.md](../networks.md), [../kernel.md](../kernel.md), [../data.md](../data.md),
  [../detection.md](../detection.md).
