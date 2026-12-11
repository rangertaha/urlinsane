# tos — Token Order Swap

## Summary

| | |
|---|---|
| Family | Token structure |
| Mode | Learned |
| Rust kind | `structure.token_order` |
| Intent prior | mixed |
| Classes | All: `Domain` (registrable label), `Package`, `Repository`, `Username`, `ContainerImage`, `CiAction`, `Email` (local part) |

A name's word tokens are written in another order while the separators stay in place:
`node-fetch` → `fetch-node`, `shop-online` → `online-shop`, `2024example` → `example2024`. Nothing is
misspelled, so no character-level kind can reach it. [cs](cs.md) transposes characters, which turns
`shop-online` into `shpo-online`.

## What it captures

The teacher splits on explicit separators and on letter–digit joins. It keeps the separator
sequence fixed and emits every permutation for up to four tokens (at most 23 variants). Beyond four
it emits only the reversal and each adjacent swap, because 8 tokens would be 40,320 orderings.

Registries are where this matters. Multi-word names are the convention there, and ecosystem prefixes
flip naturally: `node-X` / `X-node`, `python-X` / `X-python`, `X-js` / `js-X`. The 2017 npm
malware wave included `mssql-node` for `node-mssql`. A developer remembers the words, not their
order.

Class matters less here than for the other structure kinds, but it still matters. A Go module path
is reordered only within an element, never across `/`. An npm scope is not a token (`@scope/a-b`
keeps the scope, and reordering crosses only the bare name). A domain is reordered within the
registrable label (`shop-online.com` → `online-shop.com`), never across labels: a
cross-label reorder changes the registrable domain, and this kind does not produce it. Under PEP 503, reorderings that differ only in separator choice collapse, so the D dedupe
runs on registry identity.

## The network

Two networks, in sequence:

1. **L4 class segmenter** (`models/class/<class>/segmenter`, shared with [sep](sep.md)). Its
   `boundary: (B, L-1)` head finds the tokens, including unmarked boundaries (`nodefetch` →
   `node|fetch`) and letter–digit joins. Its output is `k` tokens with spans and the fixed separator
   sequence.
2. **Permutation scorer** (`models/class/<class>/permuter`). It is a small pointer network over
   token embeddings:
   - token embeddings: the segmenter's `H` mean-pooled per span, `T: (B, k, 256)`, with k ≤ 8;
   - `Context` as a `(B, 64)` FiLM embedding carrying class, registry, target embedding and
     co-occurring dependencies (a project full of `node-*` dependencies shifts the order prior);
   - the decoder emits pointer logits `(B, k)` per step for k steps, so an ordering has log-prob
     `Σ log P(π_t | π_<t, T, ctx)`.

   For k ≤ 4 the scorer ranks all permutations exactly (teacher-equivalent support). For k > 4 it
   beam-decodes, so the support is learned rather than fixed at reversals and adjacent swaps.

An alternative under consideration is a token-level LM over registry names that scores each
ordering's plausibility. The pointer network is preferred because it conditions on the original
order directly. Either way the char LM ranks the joined strings last. No `(algo, lang | layout)`
resolution applies.

## Training data

- **L0 teacher:** `rust/corpus/tos/_any/<class>.jsonl`. It gives the support (which orderings are
  legal) but no preference among them.
- **Order preference:** synced registry names give the natural order statistics per registry
  (`node-` prefix rate, `-js` suffix rate). The scorer learns that `fetch-node` is a plausible
  reordering *because* `X-node` is a pattern people use.
- **L0b observed:** advisory squats that are a permutation of a protected name's tokens.
- **Negatives:** legitimately distinct reordered pairs that are both popular and separately
  maintained, and orderings that canonicalise to the target.
- **Weighting:** observed ×4. Teacher rows for k > 4 are down-weighted, because they are a
  hand-picked subset.

## In the DAG

Generate: `canonicalise` (D) → `split` (D) → `segment` (**NN**) → `permute` (**NN**, pointer
network, top-k orderings) → `join` (D: put tokens back with the fixed separators) → `class-syntax`
(D) → `registry-canonicalise` (D) → `dedupe` (D) → `rank` (**NN**, char LM) → `intent` (**NN**) →
`emit` (D).

Detect: `canonicalise` (D) → `split` (D) → `segment` (**NN**) → `token-bag key` (D: the sorted
multiset of lowercased tokens, looked up in the target index) ∥ `encode` → `ANN retrieve` (**NN**)
→ `merge` (D) → `edit-op tagger` + `kind head` (**NN**) → `score` (**NN**) → `intent` (**NN**) →
`equivalence` (D) → `apply-policy` (D) → `emit` (D).

## Detection

A reordered name can sit far from its target in character space, and the confusability encoder is
not guaranteed to close that distance. The **token-bag key** gives exact recall instead: `fetch-node`
and `node-fetch` share the key `{fetch, node}`. The tagger gains a `token_move` op over aligned
spans, and the kind head fires `structure.token_order`. When separators also changed, it fires
`structure.separator` as well.

Evidence: `kind`, the token lists of both names, the permutation (`[1, 0]`), whether separators
moved, registry identities and `canonical_equal`, and the scorer's log-prob for the candidate's
ordering. A low log-prob ordering of a popular target that was published recently is the
intentional shape.

## Evaluation

- Segmenter boundary F1 on unmarked boundaries (`nodefetch`), the hard case for tokenisation.
- Permutation scorer: top-1 and top-3 accuracy at predicting the observed squat ordering. Kendall-τ
  against registry order statistics.
- Generation recall@10 against date-held-out advisory squats.
- Gold set: `mssql-node` / `node-mssql` as a positive. Hard negatives: legitimate reordered pairs
  where both names are long-standing and maintained by unrelated owners.

## Limits and open questions

- Mixed intent is real. Half-remembered order is an honest mistake, yet `X-node` squats of `node-X`
  are constructed. The intent head leans on metadata (age, maintainer, install scripts) more here
  than for any other structure kind.
- Should reordering cross `/` in `Repository` (`acme/tool-cli` → `tool/acme-cli`)? The teacher does
  not, and the owner is a separate node.
- Token reordering combined with an affix (`node-fetch` → `fetch-node-js`) spans this kind and
  [afx](afx.md). Composition is the class seq2seq's job, and the kind head should fire both.

## See also

- [README.md](README.md): families, modes and the kind head.
- [sep](sep.md), [hi](hi.md), [ho](ho.md), [afx](afx.md), [cs](cs.md).
- [../networks.md](../networks.md), [../kernel.md](../kernel.md), [../data.md](../data.md),
  [../detection.md](../detection.md).
