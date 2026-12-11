# rar — Repetition Adjacent Replacement

## Summary

- **Family:** Keyboard.
- **Mode:** Open.
- **Rust kind:** `keyboard.double_replace`.
- **Intent prior:** accidental.
- **Classes:** all text classes; only leaves that contain a doubled letter.
- **Network:** keyboard expert `keyboard/<layout>` (`double_replace` op), both directions,
  `_multi` fallback.

A doubled letter is typed twice on the wrong key: the finger is one key off and stays there for
both strokes.

## What it captures

`google` → `giigle` or `gppgle`, `jsonnet` → `jsobbet`, `mattermost` → `marrermost`. It is one
motor error, not two: the hand is offset and repeats the same wrong key. That is why it is its
own kind and not two [acs](acs.md) substitutions at edit distance 2. It fools people because the
doubled shape of the word survives, and `gppgle` keeps the outline of `google`.

The teacher (`internal/plugins/variant/rar`) finds every doubled character and replaces the pair
with a doubled neighbour, on every selected layout, all neighbours equally likely.

## Walkthrough

**Go test case.** `internal/plugins/variant/rar/rar_test.go`:

```go
// a doubled character replaced by a doubled neighbour.
func TestGeneratesKnownVariants(t *testing.T) {
	got := rar.Spec(varianttest.Boards()).Gen("aab")
	want := []string{"ssb", "qqb", "zzb"}
```

`varianttest.Boards()` is the real US layout (`kbdus`). `varianttest.Missing` makes it a subset
check; Go also emits `wwb` and others. The file also requires: never return the input, no
duplicates, empty input gives nothing.

**Parse.**

```
aab               google.com (Domain)
NAME              HOST
└─ CORE  aab      └─ REGISTRABLE
                     ├─ LABEL
                     │  └─ CORE  google
                     └─ SUFFIX  com
```

**Typo direction.** On `aab` the mask allows `double_replace` only at the `aa` pair, and the Go
`want` strings are its typo targets. On `google.com` only the `oo` in the `CORE` leaf qualifies;
the `SUFFIX` leaf is never touched by this kind. Samples (log-probs illustrative):

```
gppgle.com   o→p  same row   −1.4
giigle.com   o→i  same row   −1.5
gllgle.com   o→l  diagonal   −3.6   (the teacher ranks it equal to the first two)
```

**Correction direction.** `ssb` → `<keyboard.double_replace> aab`. On detect, `gppgle.com` is
decoded through the protected-domain trie: `<keyboard.double_replace> google.com`, −0.5. The
decoder prefers `o` over `l` for the intended key because `google` is in the trie and `gllgle`
is not.

**Detect** (illustrative):

```
candidate  gppgle.com                    target   google.com
kind       keyboard.double_replace
tree diff  edit leaf CORE "google": double_replace oo→pp at 1–2 (kbdus, right hand, held)
correct    −0.5     forward  −1.4        intent   0.24 (accidental; registration may raise it)
```

## The network

The same keyboard expert as [acs](acs.md), at `models/algo/keyboard/<layout>`; `rar` reads its
`double_replace` op. Key table `[K, f_geo] → [K, d_g]`; encoder `[B, L] → [B, L, d]` with key
geometry, leaf role and tree path ([tokenizer](../tokenizer.md)); `Context`, direction and kind
as prefix tokens; op head `[B, L, 5]`; key-pointer head `[B, L, K]`, one key for both positions.
The expert scores `(key, layer)` pairs across all modifier layers, and the doubled slip is weighted
by keyboard priors learned from known typos
([keyboard.md](../keyboard.md#weighting-slips-from-known-typos)).

A deterministic mask, computed from the input, sets the `double_replace` logit to `-inf` wherever
*i, i+1* is not a doubled letter. It is part of the input, not a separate operator, and it works
the same on an intended name (`oo`) and on an observed one (`pp`).

**Typo direction.** `P(variant | name, keyboard.double_replace, context)`: the key-pointer head
predicts **which neighbouring key was held** for both strokes.

**Correction direction.** `P(kind, intended | observed, context)`: the decoder emits the kind
first, then the key-pointer head predicts **which key was intended** for both positions, given
the struck key.

**Decoding.** Open, masked by the class charset. The mask also removes doubles a class forbids,
such as `--` at positions 3–4 of a DNS label (reserved for `xn--`).

**Context and resolution.** As [acs](acs.md).

## Lexicon

What this kind reads from and adds to the [lexicon](../lexicon.md), always through the class's
view ([scoped by class](../lexicon.md#scoped-by-class)):

- **Gazetteer roles read:** `CORE` and `WORD` spans, where doubled letters occur; the protected `CORE` entries.
- **Slot:** Open; the layout table supplies the neighbours.
- **Existence check:** against the class's existence role ([existence by class](../lexicon.md#existence-by-class)); a correction to a name that does not exist is discarded.
- **Facts used:** Rank and download gap of the matched target.
- **Adds back:** Confirmed squats as existence entries with an abuse fact.

## Training data

- **L0 teacher.** `rust/corpus/rar/<layout>/<class>.jsonl`. Small, because only names with a
  double produce anything; upsampled. Typo examples as-is, correction examples flipped.
- **L0b observed.** Mined pairs where a double became a doubled neighbour. Rare, so held out for
  evaluation first and used for training only once the set can be split.
- **Keystroke data (gated, later).** Hand-offset events are the direct evidence for this kind.
- **Negatives.** Two substitutions on a double with *different* wrong keys (`gpigle`), and
  doubles replaced by a non-adjacent key. Correction learns to emit `keyboard.substitute` twice,
  or no keyboard kind, for those.

## In the DAG

Generate: canonicalise (**D**) → split (**D**) → tokenize + tag (**NN**) → structure permute
(**NN**) → resolve layouts (**D**) → keyboard expert, typo direction, on the selected leaves
(**NN**) → charset / class mask (**D**) → reassemble (**D**) → merge, dedupe, registry-identity
filter (**D**) → intent head (**NN**) → emit (**D**).

This kind is **lexical**: it edits leaves of the templates the structure model samples
([tokenizer.md](../tokenizer.md#tag-permutations-generating-at-the-structure-level)).

Detect: canonicalise (**D**) → split (**D**) → tokenize + tag (**NN**) → correction beam over the
protected-name trie (**NN**) → backstop: ANN retrieval (**NN**) and exact structural keys (**D**)
→ forward check, typo direction (**NN**) → tree diff (**D**) → intent head (**NN**) → score,
apply-policy, emit (**D**).

## Detection

The correction beam returns `(target, keyboard.double_replace, log-prob)`; the ANN backstop adds
what it missed. A correction to a name the [lexicon](../lexicon.md) does not know is discarded,
and generated variants carry a registered / unregistered flag from it. The forward check scores
`P(candidate | target, keyboard.double_replace, context)`. The finding carries the target, the
tree diff (positions *i*, *i+1*, intended and typed key), the **key pair and layout**, and both
log-probs. Without this kind the pair would read as two substitutions at distance 2, which looks
more deliberate than it is. Naming it keeps the accidental prior attached. The evidence cites the matching [pattern](../networks.md#the-core-types) when one exists (`oo → pp` on `kbdus`, keystroke level).

## Evaluation

- **Typo hit-rate@N** on the small held-out observed set, with a confidence interval.
- **Teacher-variant recovery** per layout (the Go `want` list is a floor).
- **Correction top-1 / top-5** on observed pairs and known squats, with the right kind token.
- **Kind confusion:** a true double replace corrected as two `keyboard.substitute`, and reverse.
- **Beam vs backstop recall:** found by the trie beam alone versus only through ANN.
- **Precision on hard negatives:** established names that differ only in a doubled pair.

## Limits and open questions

- The real motor error is a hand offset that can cover more than two keys (`hello` → `jr;;p`).
  Widen to "offset run", or keep the teacher's doubled-letter definition?
- Observed data is scarce; the expert may stay close to the uniform teacher for a long time.
- A doubled letter is also a misspelling target (`ocurrence`, `misspelling.word`). Correction
  emits both kind tokens with probabilities.

## See also

- [README.md](README.md) — directions, decoding modes, families.
- [acs.md](acs.md) — the shared keyboard expert.
- [aci.md](aci.md), [cr.md](cr.md) — neighbouring kinds.
- [../networks.md](../networks.md) — editor and lexical experts.
- [../tokenizer.md](../tokenizer.md) — name tree, roles, structure permutation.
- [../lexicon.md](../lexicon.md) — protected names and existence checks.
- [../detection.md](../detection.md) — correct-then-match and findings.
- [../data.md](../data.md) — teacher corpus, observed pairs, keystroke data.
