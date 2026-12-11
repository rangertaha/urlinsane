# acs — Adjacent Character Substitution

## Summary

- **Family:** Keyboard.
- **Mode:** Open.
- **Rust kind:** `keyboard.substitute`.
- **Intent prior:** accidental.
- **Classes:** all text classes; strongest signal on `Domain`, `Package`, `Username`.
- **Network:** keyboard expert `keyboard/<layout>` (editor, leaf level), both directions,
  `_multi` fallback.

One intended key is replaced by a key next to it on the physical board.

## What it captures

The finger lands on a neighbour of the key it aimed at: `google` → `goofle` (`g`→`f`),
`example` → `ezample` (`x`→`z` on US QWERTY). The same intent slips differently on another
board: `amazon` slips to `smazon` or `wmazon` on QWERTY, but not on AZERTY, where the letter
neighbours of `a` are `z` and `q`. The result is one character off, and the wrong character is
the one the reader's own fingers would produce. It is also what users really type into address
bars and `pip install`, so squatters register the likeliest slips of a popular name.

The teacher (`internal/plugins/variant/acs`) replaces every character with every neighbour
within the default strike radius, on every selected layout, all equally likely. Real slips are
not uniform: same-row neighbours beat diagonal ones, and slips cluster mid-word.

## Walkthrough

**Go test case.** `internal/plugins/variant/acs/acs_test.go`:

```go
// a key adjacent to one typed instead of it.
func TestGeneratesKnownVariants(t *testing.T) {
	got := acs.Spec(varianttest.Boards()).Gen("abc")
	want := []string{"sbc", "qbc", "zbc"}
```

`varianttest.Boards()` is the real US layout (`kbdus`). The check is a subset check
(`varianttest.Missing`), so Go also emits `wbc`, `avc`, `abx` and more. The same file states
rules the Rust side keeps: never return the input, no duplicates, empty input gives nothing.

**Parse.** The test input and a realistic PyPI name are single-leaf trees:

```
abc               requests (Package, PyPI)
NAME              NAME
└─ CORE  abc      └─ CORE  requests
```

**Typo direction.** On `abc`, the teacher's `sbc`, `qbc`, `zbc` are typo targets for the
expert. On `requests` it samples (log-probs illustrative):

```
reqiests   u→i  same row        −1.1
requesrs   t→r  same row        −1.6
rewuests   q→w  same row        −1.9
reqjests   u→j  diagonal        −4.2   (the teacher ranks it equal to the first)
```

**Correction direction.** `sbc` → `<keyboard.substitute> abc`: the decoder emits the kind token,
then the intended name. On detect, `reqiests` is decoded through the PyPI protected-name trie
and only real names can come out: `<keyboard.substitute> requests`, −0.3.

**Detect** (illustrative):

```
candidate  reqiests                      target   requests (PyPI)
kind       keyboard.substitute
tree diff  edit leaf CORE "requests": substitute u→i at 3 (kbdus, same row, right hand)
correct    −0.3     forward  −1.1        intent   0.18 (accidental; metadata may raise it)
```

## The network

A **lexical expert** at `models/algo/keyboard/<layout>`: an editor at leaf level, keyed by
layout (`kbdus`, `kbdfr`, `kbdgr`, ...). The class editor's kind token `keyboard.substitute`
routes the leaf edit to it. Layout is **data, not code**: every key is a geometry vector, so a
new layout is a geometry table.

- **Key table.** One row per `(key, layer)` output, `K` rows: centre `x`, `y`, width, row,
  column, finger, hand, layer, and whether it is a dead key. A small MLP embeds it:
  `[K, f_geo] → [K, d_g]`.
- **Encoder.** Each character with the geometry of the key that types it, its leaf role and tree
  path ([tokenizer](../tokenizer.md)): `[B, L] → [B, L, d]`. `Context`, direction and kind are
  prefix tokens. A slip inside `CORE` is weighted differently from one in an affix.
- **Op head** `[B, L, 5]` over `{keep, substitute, insert_before, insert_after,
  double_replace}`. `acs` reads `substitute`; [aci](aci.md) and [rar](rar.md) read the others.
  Layer misses and dead-key slips need no extra op: they are substitutions or insertions over
  `(key, layer)` rows, labelled with their own experimental kind tokens `keyboard.layer_miss` and
  `keyboard.dead_key` ([keyboard.md](../keyboard.md#kinds)). Dropped, doubled and swapped
  characters are [co](co.md), [cr](cr.md) and [cs](cs.md), on the class editor.
- **Key-pointer head** `[B, L, K]`, attending to the key table. The output vocabulary is the key
  table, so no output layer depends on the layout.

**Layers and weights.** Because the table spans every modifier layer (base, Shift, Caps, AltGr,
dead keys), the expert scores `(key, layer)` pairs, so a missed Shift (`_` → `-`) or a neighbour on
another layer is one decode step. Slips are weighted by keyboard priors learned from known typos,
applied as a log-prior on the key-pointer head
([keyboard.md](../keyboard.md#weighting-slips-from-known-typos)).

**Typo direction.** `P(variant | name, keyboard.substitute, context)`: the key-pointer head
predicts **which neighbouring key was struck**. **Correction direction.** `P(kind, intended | observed, context)`: the decoder emits the kind
first, then the key-pointer head predicts **which key was intended** given the struck key.

**Decoding.** Open, masked by the class charset (lowercase for npm, LDH for `Domain`). On detect
the correction beam is also constrained to the protected-name trie.

**Context and resolution.** `language` / `script` give a layout prior (`de` → `kbdgr`); a
layout in the `Context`'s input surface (declared by the scenario or the caller) wins.
`(keyboard, layout)` resolves to that expert, layouts with identical key tables on every layer
share weights by alias (identical letter adjacency is not enough: US and UK differ on Shift),
and anything else falls back to `keyboard/_multi`.

## Lexicon

What this kind reads from and adds to the [lexicon](../lexicon.md), always through the class's
view ([scoped by class](../lexicon.md#scoped-by-class)):

- **Gazetteer roles read:** `CORE` and `WORD` spans, so a slip is located in the part it hits; the protected `CORE` entries.
- **Slot:** Open. The key geometry comes from the layout table, not the lexicon.
- **Existence check:** against the class's existence role ([existence by class](../lexicon.md#existence-by-class)); a correction to a name that does not exist is discarded.
- **Facts used:** Rank and download gap of the matched target.
- **Adds back:** Confirmed squats add `DOMAIN`/`PACKAGE` entries with an abuse fact; nothing is added to the vocabulary roles.

## Training data

- **L0 teacher.** `rust/corpus/acs/<layout>/<class>.jsonl`, low weight. Each pair is a typo
  example and, flipped, a correction example.
- **L0b observed.** Mined typo → fix pairs (GitHub Typo Corpus, Wikipedia revisions; Birkbeck is held out for evaluation)
  that align to one adjacent-key substitution. Correction examples natively, typo examples
  flipped. Upweighted: they carry the real slip frequencies.
- **Negatives.** Non-adjacent substitutions and non-adjacent homoglyph swaps: unlikelihood
  targets on the key-pointer head, and wrong-kind targets for the kind token.

## In the DAG

Generate: canonicalise (**D**) → split (**D**) → tokenize + tag (**NN**) → structure permute
(**NN**) → resolve layouts (**D**) → keyboard expert, typo direction, on the selected leaves
(**NN**) → charset mask (**D**) → reassemble (**D**) → merge, dedupe, registry-identity filter
(**D**) → intent head (**NN**) → emit (**D**). The kind is **lexical**: it edits leaves of the
[structure templates](../tokenizer.md#tag-permutations-generating-at-the-structure-level).

Detect: canonicalise (**D**) → split (**D**) → tokenize + tag (**NN**) → correction beam over the
protected-name trie (**NN**) → backstop: ANN retrieval (**NN**) and exact structural keys
(**D**) → forward check, typo direction (**NN**) → tree diff (**D**) → intent head (**NN**) →
score, apply-policy, emit (**D**).

## Detection

The correction beam returns `(target, keyboard.substitute, log-prob)`. A correction to a name
the [lexicon](../lexicon.md) does not know is discarded, and generated variants carry a
registered / unregistered flag from it. The ANN backstop adds targets the beam missed; this kind
has no exact structural key of its own. The forward check scores `P(candidate | target,
keyboard.substitute, context)` under each plausible layout and keeps the best. The finding
carries the target, the tree diff (leaf, role, position, intended and typed char), the **key
pair and layout** (`x`→`z` on `kbdus`, 1.0 key units, same row, left ring finger), and both
log-probs. The accidental prior and a `CORE` edit at distance 1 keep intent low unless metadata
(new package, download gap, install scripts) raises it. The evidence cites the matching [pattern](../networks.md#the-core-types) when one exists (`u → i` on `kbdus`, keystroke level).

## Evaluation

- **Typo hit-rate@N** on held-out observed slips; must beat the uniform teacher.
- **Teacher-variant recovery** per layout in the top N (the Go `want` lists are a floor).
- **Correction top-1 / top-5** on observed pairs and known squats, with the right kind token.
- **Beam vs backstop recall:** known slips the trie beam finds alone versus only through ANN.
- **Precision on hard negatives:** established names one adjacent key apart.

## Limits and open questions

- `o`→`0` is both a slip (adjacent on US QWERTY) and a homoglyph ([hr](hr.md)). Correction
  emits both kind tokens with probabilities; the intent head settles the reading.
- Layout attribution is weak for slips adjacent on most layouts. Report "any QWERTY"?
- Touch-screen slips follow touch targets, not key adjacency, and are generated by the
  `touch/<layout>` expert ([coverage.md](../coverage.md#new-channels)); this kind stays physical.

## See also

- [README.md](README.md) — directions, decoding modes, families.
- [aci.md](aci.md), [rar.md](rar.md) — the other ops of the same expert.
- [../networks.md](../networks.md) — editor, lexical experts, intent head.
- [../tokenizer.md](../tokenizer.md) — name tree, roles, structure permutation.
- [../lexicon.md](../lexicon.md) — protected names and existence checks.
- [../detection.md](../detection.md) — correct-then-match and findings.
- [../data.md](../data.md) — teacher corpus, observed pairs, keystroke data.
