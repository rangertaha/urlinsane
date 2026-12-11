# bf — Bit Flipping

## Summary

- **Family:** Character edit.
- **Mode:** Hybrid.
- **Rust kind:** `edit.bitflip`.
- **Intent prior:** machine (neither accidental human slip nor crafted lookalike).
- **Classes:** `Domain` first; other classes enumerated but ranked low unless data says otherwise.
- **Networks:** D bit-flip enumerator (propose), class ranker (score); layout- and language-free.

One bit of one byte of the name flips in memory or on the wire, and the machine asks for a
different name than the one the user typed.

## What it captures

`microsoft.com` → `mic2osoft.com` (`r` 0x72 → `2` 0x32, bit 6), `cnn.com` → `snn.com` (`c`
0x63 → `s` 0x73, bit 4), `google.com` → `goofle.com` (`g` 0x67 → `f` 0x66, bit 0). This is
**bitsquatting**: faulty or hot DRAM, a cosmic-ray upset or a bad cable corrupts a stored
hostname, and the resolver looks up the flipped name. No person makes the error and no person
reads the result, so it fools nobody; it simply receives traffic. The value of a bitsquat is
proportional to the target's query volume, which is why only very popular targets are worth it.

The teacher (`pkg/typo.BitFlipping`, wrapped by `internal/plugins/variant/bf`) flips each of the
8 bits of each byte, giving exactly `8 × len(bytes)` strings with no filtering: it emits case
changes, control characters and invalid bytes along with the useful variants.

## The network

The candidate set is closed and exactly enumerable, so a network would only add error by
learning to enumerate it. The work is split:

- **Bit-flip enumerator (D).** Over the canonical name's bytes (for `Domain`, the ASCII
  A-label form, so a flip inside an `xn--` label yields a different Unicode name), flip each
  bit: `8 × n` raw candidates. It then drops, deterministically:
  - flips of bit 5 on letters (`0x20`, a case change), which canonicalisation folds back to the
    input;
  - flips that leave the class charset (bit 7 always does; LDH for `Domain`, the registry's
    alphabet for packages);
  - candidates that break class structure (a label starting or ending with `-`, an empty label).
  A letter usually keeps 4–5 of its 8 flips. Flips of `.` (0x2E → `n` 0x6E, bit 6) are kept:
  bit errors do not respect labels, so the enumerator runs over the whole name, not per span.
- **Class ranker (NN).** A small head at `models/class/<class>/ranker` scores each survivor.
  Input per candidate: target and candidate embeddings from the confusability encoder
  `[B, d] + [B, d]`, the bit index one-hot `[B, 8]`, the relative byte position and label index
  `[B, 2]`, and `Context` `[B, d_c]` (registry, target popularity). An MLP gives `[B, 3]`:
  soft **validity** (would a client or resolver really request it), **registrability** (is it
  registrable in that suffix or registry, and is it free or taken), and **plausibility** (is it
  worth squatting, given the target's traffic). The ranking score is the sum of the three
  log-probabilities, standing in for `P(variant | target, context)`.

`Algorithm::propose(span, &Context)` for `bf` runs the enumerator and returns ranked `Rewrite`s.
There is no `models/algo/` weight set and no language or layout key.

**Context.** `ecosystem / registry` sets the charset and structure rules and the registrable
suffixes. `target embedding` and the target's popularity drive plausibility. `language /
script` is ignored.

## Training data

- **L0 teacher.** `rust/corpus/bf/_any/<class>.jsonl`: the kind has no language or
  layout. The teacher's output is the enumerator's input before filtering, so
  it is used to test the enumerator (the filtered teacher set must equal the enumerator's
  output), not to train a generator.
- **Ranker positives.** Bit-flip variants of popular targets that are actually registered by
  someone other than the target's owner, from public data (zone files, certificate
  transparency logs, published bitsquatting studies).
- **Ranker negatives.** Valid flips of the same targets that nobody registered, and flips owned
  defensively by the target's owner.
- **Weighting.** Examples are weighted by target popularity, because that is where bitsquats
  exist. There are no L0b observed human pairs for this kind; people do not make bit errors.

## In the DAG

Generate: canonicalise (**D**) → bit-flip enumerator (**D**) → charset / structure filter
(**D**) → class ranker (**NN**) → merge with other kinds, dedupe (**D**) → intent head annotate
(**NN**) → emit (**D**). The char LM is not applied: bitsquats need not be pronounceable.

Detect: canonicalise (**D**) → split (**D**) → encode (**NN**) → ANN retrieval plus a
same-length prefilter (**NN** + **D**) → bit-diff check (**D**) → edit-op tagger + kind head
(**NN**) → class ranker (**NN**) → intent head (**NN**) → merge, score, apply-policy, emit
(**D**).

## Detection

The bit-diff check is exact: the candidate and the target have the same byte length and differ
in exactly one byte whose XOR has a single bit set. When it holds, `edit.bitflip` is set
deterministically; the kind head is not asked to guess it. It may still add other labels:
`goofle` is a bit flip and an adjacent-key slip ([acs](acs.md)) at once.

The finding carries the target, the **byte offset, the bit index, and the original and flipped
bytes** (`offset 3, bit 6, 0x72 'r' → 0x32 '2'`), the label the flip fell in, the A-label and
U-label if punycode is involved, and the ranker's three scores.

Intent: the **machine** prior tells the intent head the *edit* came from neither a human hand
nor a crafted lookalike. A bitsquat registration is still deliberate, so risk comes from the
target's popularity and from registration metadata (registrant differs from the target's
owner, recent registration), not from how readable the name is.

## Evaluation

- **Enumerator exactness:** the filtered teacher set equals the enumerator's output for every
  input (a test, not a metric).
- **Hit-rate@N:** registered bitsquats of held-out popular targets in the top N, split by
  registration date so later registrations are predicted from earlier data.
- **Ranker AUC:** registered vs. unregistered flips.
- **Observed recall (detect):** known bitsquats from published studies recognised as
  `edit.bitflip`.
- **Precision on hard negatives:** short legitimate names one bit apart owned by unrelated
  organisations (three-letter domains), which must not be flagged on the bit flip alone.

## Limits and open questions

- The intent head scores `P(intentional)`. Does "machine" need a third output, or is it enough
  as a prior feature?
- Is `bf` worth running for any class other than `Domain` (container registry hostnames,
  perhaps)? The scenario could disable it per class.
- Flips in non-ASCII text before IDNA encoding produce invalid UTF-8; enumerating only the
  A-label form ignores them. That seems right for DNS, but is unverified for other classes.

## See also

- [README.md](README.md) — the families, modes and the kind head.
- [acs.md](acs.md) — adjacent-key slips that overlap single-bit flips.
- [../networks.md](../networks.md) — the confusability encoder and the intent head.
- [../kernel.md](../kernel.md) — D and NN operators, canonicalisation.
- [../data.md](../data.md) — teacher corpus and stored registrations.
- [../detection.md](../detection.md) — metadata signals and evidence.
