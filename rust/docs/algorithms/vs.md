# vs — Vowel Swapping

## Summary

- **Family:** Orthography & sound.
- **Mode:** Open.
- **Rust kind:** `misspelling.vowel`.
- **Intent prior:** accidental.
- **Classes:** all word-bearing classes: `Domain`, `Package`, `Repository`, `ContainerImage`,
  `Username`, `Email`, and brand and organisation names (class `Unclassed`).
- **Network:** lexical expert `misspelling/<lang>`, leaf level, masked to the language's vowels,
  both directions, `_multi` fallback.
## What it captures

One vowel written as another: `google` → `gaogle`, `example` → `ixample`, `definite` → `definate`,
`separate` → `seperate`, `independent` → `independant`, `calendar` → `calender`. The teacher also
emits the systematic form where every occurrence of a vowel changes (`google` → `gaagle`), which is
rarer but registrable.

It fools people because unstressed vowels carry little information. In English most of them reduce
to a schwa, so `-ant` / `-ent`, `-able` / `-ible` and `-er` / `-ar` are spelled from memory, not
from sound, and a reader skimming the consonant skeleton (`g_gl_`) does not check them. The effect
is language-specific: strong in English, Danish and Russian (vowel reduction), weak in Spanish and
Italian, where spelling follows sound, and different again in Arabic, where short vowels are not
written and the vowel inventory is the long-vowel letters (`ا و ي ى`), their hamza carriers and
the optional short-vowel marks (harakat).

The Go teacher (`internal/plugins/variant/vs`) substitutes each vowel in
`datasets/languages/<lang>/vowel.lst` (en `a e i o u`, de adds `ä ö ü`, ja is kana) for every other,
one position at a time plus the all-occurrences form. That is a uniform distribution over a closed
inventory. Real vowel errors are not uniform: `e` ↔ `a` in a suffix is common, `u` → `i` in a
stressed syllable is not.

## Walkthrough

**Go test case.** From `internal/plugins/variant/vs/vs_test.go`:

```go
// each vowel replaced by every other vowel.
func TestGeneratesKnownVariants(t *testing.T) {
	got := vs.Spec(varianttest.Langs()).Gen("ab")
	want := []string{"eb", "ib", "ob", "ub"}
	...
```

`varianttest.Langs()` is one fixture language, `xx`, with vowels `a e i o u`. The check is a subset
(`varianttest.Missing`). The other tests state rules Rust keeps: never return the input, no
duplicates, empty input gives nothing.

**Parse.** The test input, and a realistic `Package` (npm):

```
ab                       independent-calendar
NAME                     NAME (Package)
└─ CORE_PHRASE           └─ CORE_PHRASE
   └─ CORE  ab              └─ CORE
                               ├─ WORD  independent
                               └─ WORD  calendar   ─compound(-)→ independent
```

**Typo direction.** The vowel mask allows only position 0 of `ab` to change, so every sample has the
shape of a Go output; `eb`, `ib`, `ob`, `ub` are all training targets (weight 0.2). For the
realistic name, the structure model selects both `WORD` leaves (illustrative):

```
<typo> <misspelling.vowel> independent  →  independant  −0.6 · indipendent  −2.4 · indupendent  −5.8
<typo> <misspelling.vowel> calendar     →  calender     −0.5 · calandar     −2.9
```

The teacher gives every swap the same weight; the network puts the reduced, unstressed vowels first.

**Correction direction.** `<correct> eb` → `<misspelling.vowel> ab`, undoing a Go `want`. On detect,
`independant-calendar` decodes through the protected-name trie to
`<misspelling.vowel> independent-calendar`, and the vowel-only diff check confirms the label.

**Detect** (illustrative):

```
candidate  independant-calendar
target     independent-calendar
kind       misspelling.vowel
tree diff  edit leaf WORD "independent": substitute e → a at 8
log-prob   correct −0.3 · forward −0.6
intent     0.2 (accidental prior)
```

## The network

**Lives in `misspelling/<lang>`**, not `phonetic/<lang>`. A vowel swap is an orthographic error: the
writer usually hears the right word and spells the reduced vowel wrong. The phonetic model would
call `definate` and `definite` the same sound and could not say which spelling people write; the
misspelling model is trained on exactly those observed choices. Sharing the network with [cm](cm.md)
also means vowel errors in the observed corpus teach both kinds.

A leaf-level edit of the class editor, routed by `<misspelling.vowel>` to the `misspelling/<lang>`
lexical expert described in [cm](cm.md):

- **Typo direction** (`<typo>`, `<misspelling.vowel>`): word span → N rewrites that change vowels
  only, with log-probs `[B, N]`, default N = 16 (the space per word is small).
- **Correction direction** (`<correct>`): observed span → kind token, then the intended span.
  `independant` → `<misspelling.vowel> independent`.
- **Vowel mask:** the language's vowel inventory (the L1 `vowel` relation, from `vowel.lst`) becomes
  a per-position mask `[B, L]`, an input feature in both directions. In the typo direction it also
  masks the decoder: at a non-vowel position only the source character may be emitted, so every
  sample is a vowel swap by construction. In the correction direction a **D** check confirms the
  emitted kind: the diff between observed and intended must touch vowel positions only.
- **Decoding:** Open; the vowel mask narrows it per position, but no vocabulary trie is involved.
- **Context fields that matter:** `language` and `script` (they pick the network and the
  inventory); `ecosystem` a little.

`(misspelling, lang)` resolves to `models/algo/misspelling/<lang>` or
`models/algo/misspelling/_multi`. On `_multi` the vowel mask still comes from the language's own
`vowel` relation, so a language with a vowel list but no model still gets correctly shaped output.

## Lexicon

What this kind reads from and adds to the [lexicon](../lexicon.md), always through the class's
view ([scoped by class](../lexicon.md#scoped-by-class)):

- **Gazetteer roles read:** `WORD` per language and the language's vowel inventory; `CORE`.
- **Slot:** Open, masked to the language's vowels.
- **Existence check:** against the class's existence role ([existence by class](../lexicon.md#existence-by-class)); a correction to a name that does not exist is discarded.
- **Facts used:** Word frequency per language.
- **Adds back:** Confirmed squats as existence entries.

## Training data

- **L0 teacher:** `rust/corpus/vs/<lang>/<class>.jsonl`. Every vowel substitution, uniform. Weight
  0.2 in both directions, so the network learns shape and coverage, not the distribution.
- **L0b observed:** the subset of mined `typo → fix` pairs (Wikipedia revisions, GitHub Typo Corpus;
  Birkbeck is held out, as in [cm](cm.md)) and of `misspelling.lst` pairs whose alignment is only vowel-for-vowel substitutions.
  Correction data natively, typo data flipped. Weight 1.0. This gives `-ant` / `-ent` its real
  probability.
- **Ambiguous pairs:** vowel swaps that make another real word (`bat` / `bet`, `form` / `farm`) stay
  positives for generation but are marked for the intent head: the result is often a legitimate
  distinct name.
- **Splits:** by correct word, as in [cm](cm.md).

## In the DAG

Generate path: **D** canonicalise → **D** split → **NN** tokenize and tag
([tokenizer](../tokenizer.md)) → **NN** structure permute (selects `WORD` / `CORE` leaves) → **D**
resolve `(misspelling, lang)` → **D** build vowel mask → **NN** `misspelling/<lang>`, `<typo>`
`<misspelling.vowel>`, masked decode on each selected leaf → **D** reassemble → **D** merge → **D** dedupe, registry-identity filter → **D** existence check ([lexicon](../lexicon.md): registered or unregistered) → **NN** intent head → **D** emit.

Detect path: **D** canonicalise → **D** split → **NN** tokenize and tag → **NN**
`misspelling/<lang>`, `<correct>`, beam over the protected-name trie → **D** vowel-only diff check
on each hit → **NN** backstop (ANN retrieval) → **NN** forward check, `<typo>` `<misspelling.vowel>`
→ **D** tree diff → **NN** intent head with metadata → **D** score / merge → **D** apply-policy → **D** emit.

## Detection

The correction beam maps `gaogle` to `(google, misspelling.vowel, log-prob)`; the vowel-only diff
check makes the label exact. ANN retrieval is the backstop for targets the beam missed; there is no
exact structural key for this kind. The forward check separates the plausible (`independant`, high
`P(observed | target)`) from the uniform-but-rare (`indupendent`).

Evidence: target, the changed token and its role, positions and vowel pairs (`e → a` at 8), single
or systematic swap, correction and forward log-probs, language, resolved model id. The evidence cites the matching [pattern](../networks.md#the-core-types) when one exists (`ent → ant`, character level).

## Evaluation

- **Typo hit-rate@N** (N = 5, 16) on held-out observed vowel misspellings.
- **Teacher-variant recovery:** partial by design; report it, do not gate on it.
- **Correction top-1 / top-5** on held-out observed vowel pairs (open) and on known vowel-swap
  squats against the protected trie, with kind `misspelling.vowel`.
- **Beam vs backstop recall** for this kind.
- **Precision on hard negatives:** vowel-distinct real words (`bat` / `bet`, `form` / `farm`),
  registry pairs that differ by one vowel where both names are old, popular and independently
  maintained, and Spanish or Italian names where the swap changes the sound.
- Gold-set cases: `definate`, `seperate`, `independant`, `calender`, `gaogle`.

## Limits and open questions

- Accented vowels (`é` / `e`, `ü` / `u`) sit between this kind and [cm](cm.md). Proposal: dropping a
  diacritic is `misspelling.word`, swapping base vowels is `misspelling.vowel`.
- `y` and `w` act as vowels in some languages and positions; the inventory is a flat list.
- For abjads (Arabic, Hebrew) omission of a vowel letter is more common than substitution. Does vs
  need an omit op there?
- The systematic (all occurrences) form has almost no observed support. Keep it from the teacher at
  low weight, or drop it?

## See also

- [README.md](README.md): the index, directions and modes.
- [cm](cm.md): the shared `misspelling/<lang>` network.
- [gr](gr.md): sound-preserving grapheme swaps, the phonetic counterpart.
- [../networks.md](../networks.md), [../kernel.md](../kernel.md), [../data.md](../data.md),
  [../detection.md](../detection.md).
