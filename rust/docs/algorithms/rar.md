# rar — Repetition Adjacent Replacement

## Summary

- **Family:** Keyboard.
- **Mode:** Learned.
- **Rust kind:** `keyboard.double_replace`.
- **Intent prior:** accidental.
- **Classes:** all text classes; only spans that contain a doubled letter.
- **Network:** `keyboard/<layout>` slip model (`double_replace` op), `_multi` fallback.

A doubled letter is typed twice on the wrong key: the finger is one key off and stays there for
both strokes.

## What it captures

`google` → `giigle` or `gppgle`, `jsonnet` → `jsobbet` (`n` → `b` held for both strokes), `mattermost` → `marrermost` (`t` → `r`). It is one motor error, not
two: the hand is offset and repeats the same wrong key. That is why it is its own kind and not
two [acs](acs.md) substitutions, which would be edit distance 2 and far less likely.

It fools people because the doubled shape of the word survives. Readers recognise words by
outline, and `gppgle` keeps the outline of `google`.

The teacher (`internal/plugins/variant/rar`) finds every position where a character equals the
next one and replaces the pair with a doubled neighbour of that character, on every selected
layout. Every neighbour is equally likely in the teacher.

## The network

The same `keyboard/<layout>` network as [acs](acs.md), at `models/algo/keyboard/<layout>`;
`rar` reads its `double_replace` op.

- Key table `[K, f_geo] → [K, d_g]`; span encoder `[B, L] chars → [B, L, d]` with key
  geometry and a `Context` prefix token.
- Op head `[B, L, 5]`. `double_replace` is only legal at a position *i* where `span[i] ==
  span[i+1]`; a deterministic mask computed from the input sets its logit to `-inf`
  elsewhere. The mask is part of the input, not a separate operator.
- Key-pointer head `[B, L, K]` for the struck key; the same key fills both positions.

`propose` returns the top N `(position, key)` pairs. Spans without a doubled letter return
nothing for this kind at no extra cost, because the op is masked out in the shared pass.

**Context.** Same as acs: `language` / `script` give the layout prior, `ecosystem / registry`
the charset mask. The mask also removes doubles a class forbids, such as `--` in positions 3–4
of a DNS label (reserved for `xn--`).

**Resolution.** `(keyboard, layout)` → layout weights, aliasing layouts with identical
adjacency, else `keyboard/_multi`.

## Training data

- **L0 teacher.** `rust/corpus/rar/<layout>/<class>.jsonl`. It is small, because only names
  with a doubled letter produce anything; upsampled so the op head sees enough of it.
- **L0b observed.** Mined pairs where a doubled letter became a doubled neighbour. They are
  rare, so the observed set is small; it is held out for evaluation first and used for training
  only once it is large enough to split.
- **Keystroke data (gated, later).** Hand-offset events (several consecutive keys shifted by
  one) are the direct evidence for this kind.
- **Negatives.** Two independent substitutions on a doubled letter with *different* wrong keys
  (`gpigle`), and doubles replaced by a non-adjacent key, so the kind head learns that the
  single held offset is what defines `keyboard.double_replace`.

## In the DAG

Generate: canonicalise (**D**) → split (**D**) → resolve layouts (**D**) →
`keyboard/<layout>` slip model (**NN**) → charset / class mask (**D**) → merge, dedupe (**D**)
→ char LM rank (**NN**) → intent head annotate (**NN**) → emit (**D**).

Detect: canonicalise (**D**) → split (**D**) → encode (**NN**) → ANN retrieval (**NN**) →
edit-op tagger + kind head (**NN**) → slip model scores the double replace (**NN**) →
key-geometry lookup (**D**) → intent head (**NN**) → merge, score, apply-policy, emit (**D**).

## Detection

The tagger marks two adjacent `substitute` positions. The kind head raises
`keyboard.double_replace` when the target has a doubled letter there and the candidate has the
same wrong character in both places, adjacent to the original under a plausible layout. The
finding carries:

- the target and the edit path (positions *i* and *i+1*, intended `o`, typed `p`);
- the **key pair and layout**: `o`→`p` on `kbdus`, 1.0 key units, right hand, held for two
  strokes;
- the slip log-prob and the kind label.

Without this kind, the pair would read as two substitutions at edit distance 2, which looks
more deliberate than it is. Naming it keeps the accidental prior attached.

## Evaluation

- **Teacher-variant recovery** per layout.
- **Hit-rate@N on observed pairs**, on the small held-out set, with a confidence interval.
- **Observed-pair recall (detect)** for `keyboard.double_replace`.
- **Kind confusion:** how often a true double replace is labelled as two `keyboard.substitute`
  edits, and the reverse.
- **Precision on hard negatives:** established names that differ only in a doubled letter
  pair (`ll` / `tt` forms of a word), which must not be flagged.

## Limits and open questions

- The real motor error is a hand offset that can cover more than two keys (`hello` →
  `jr;;p`). Should this kind widen to "offset run", or stay limited to doubled letters as the
  teacher defines it?
- Observed data is scarce; the network may stay close to the uniform teacher for a long time.
- A doubled letter is also a common misspelling target (`ocurrence`); that is
  `misspelling.word`, and the kind head must keep the two apart.

## See also

- [README.md](README.md) — the families, modes and the kind head.
- [acs.md](acs.md) — the shared keyboard network.
- [aci.md](aci.md), [cr.md](cr.md) — neighbouring kinds.
- [../networks.md](../networks.md) — instancing per layout.
- [../kernel.md](../kernel.md) — the DAG operators.
- [../data.md](../data.md) — teacher corpus, observed pairs, keystroke data.
- [../detection.md](../detection.md) — evidence and findings.
