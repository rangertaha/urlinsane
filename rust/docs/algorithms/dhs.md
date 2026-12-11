# dhs — Dot Hyphen Substitution

## Summary

| | |
|---|---|
| Family | Token structure |
| Mode | Learned |
| Rust kind | `structure.dot_hyphen` |
| Intent prior | intentional-leaning |
| Classes | `Domain` (whole host), `Package` (npm, Go module paths; a no-op on PyPI, invalid on crates.io), `Repository`, `Username` (where `.` is allowed) |

A `.` becomes a `-`, or a `-` becomes a `.`. The teacher does it one position at a time and then all
positions at once, in both directions: `a.b-c` gives `a-b-c`, `a.b.c` and the full swaps.

## What it captures

- **Domain, dot to hyphen.** `login.example.com` → `login-example.com`. The reader still sees
  "login" and "example". The registrable domain is now `login-example.com`, which anyone can
  register. This is the classic phishing construction, and it is why the prior is intentional.
- **Domain, hyphen to dot.** `my-bank.com` → `my.bank.com` moves the registrable domain to
  `bank.com`. The variant is only a threat when the attacker controls `bank.com`, which is rare, so
  most hyphen-to-dot domain variants are dropped as not ownable. Inside the suffix, `example.co.uk` →
  `example-co.uk` is a direct `.uk` registration and is ownable.
- **Package.** On npm `socket.io-client`-style names flip into distinct names. On PyPI, PEP 503
  normalises `[-_.]+` to `-`, so `zope.interface` and `zope-interface` are the **same project**: `dhs`
  produces no distinct PyPI package at all. On crates.io `.` is not allowed. In a Go module path the
  host element's dots are structural, so only later elements are varied, and `gopkg.in/yaml.v3` →
  `gopkg.in/yaml-v3` is a different module.

Why it fools people: dots and hyphens both read as "separator", and a reader parses a host left to
right without finding the registrable boundary. On common keyboard layouts the two keys are far
apart, so an accidental swap is unlikely. Most observed `dhs` domains were built on purpose.

## The network

L4 class **segmenter** (`models/class/<class>/segmenter`) plus the class **seq2seq**. The segmenter
inputs are the skeleton `x: (B, L)`, the gap labels `s: (B, L-1)` over `{none, "-", "_", "."}`, the PSL
boundary features `(B, L-1, 2)` for `Domain`, a kind token, and `Context` as a `(B, 64)` FiLM
embedding (class, registry, target embedding). Its heads are `boundary: (B, L-1)`,
`sep_now: (B, L-1, 4)` and `sep_edit: (B, L-1, 4)`.

For `dhs`, proposals are gaps where `s ∈ {".", "-"}` and `sep_edit` moves mass to the other one.
Context does the heavy lifting here. For PyPI the segmenter learns that `sep_edit` among `{-, _, .}`
is worthless, because the D filter downstream deletes those proposals, and training on the filtered
targets teaches the model not to spend samples there. For `Domain` it learns that a dot-to-hyphen at
the prefix/registrable boundary is the high-value gap. No `(algo, lang | layout)` resolution applies.

## Training data

- **L0 teacher:** `rust/corpus/dhs/_any/<class>.jsonl`. As with [do](do.md), the teacher sees only
  the registrable label of a domain, so it never produces `login-example.com`. A D augmentation runs
  the swap over whole protected hosts (`source = generated`).
- **L0b observed:** phishing-feed and certificate-transparency hosts of the form
  `<word>-<protected>.<tld>` that match a protected host with one dot swapped. These are the main
  positives.
- **Negatives:** PyPI pairs with equal PEP 503 identity, crates pairs that the syntax check rejects,
  and hyphen-to-dot domain variants whose new registrable domain is held by an unrelated long-standing
  owner.
- **Weighting:** observed ×4. Teacher `Package` rows on PyPI are labelled `canonical_equal` and used
  only as negatives for the kind and intent heads.

## In the DAG

Generate: `canonicalise` (D) → `split` (D) → `segment` (**NN**) → `propose` (**NN**) →
`class-syntax` (D) → `registrable` (D: recompute the PSL split, flag `attacker_ownable`) →
`registry-canonicalise` (D) → `dedupe` (D: drop variants whose registry identity equals the
target's) → `rank` (**NN**, char LM) → `intent` (**NN**) → `emit` (D).

Detect: `canonicalise` (D) → `split` (D) → `skeleton-key` (D) ∥ `encode` → `ANN retrieve` (**NN**)
→ `merge` (D) → `edit-op tagger` + `kind head` (**NN**) → `score` (**NN**) → `intent` (**NN**) →
`equivalence` (D) → `apply-policy` (D) → `emit` (D).

## Detection

The tagger emits `sep_substitute("." → "-")` or the reverse, and the kind head fires
`structure.dot_hyphen`. Because a dot-hyphen swap is a separator substitution, `structure.separator`
also fires on `Package` pairs. The two stay distinct so `Domain` findings can name the more specific
kind. Skeleton-key retrieval is exact.

Evidence: `kind`, the direction (`dot_to_hyphen` or `hyphen_to_dot`), the gap diff, registry identities
and `canonical_equal`, and for `Domain` the registrable domains, `registrable_changed`,
`attacker_ownable`, and the boundary class of the swapped gap. A PyPI candidate equal to its target
under PEP 503 is the target and is never a finding. If a lockfile names it, the lockfile names the
real package.

## Evaluation

- Recall@10 on observed `<word>-<protected>` phishing hosts held out from training.
- The rate of PEP 503-equivalent proposals before the filter. It should approach zero as the
  segmenter learns the registry, and it is tracked as a Context-sensitivity metric.
- Kind head F1, with `structure.dot_hyphen` and `structure.separator` reported jointly and
  separately.
- Gold set: CT-log phishing hosts as positives. Hard negatives: legitimate company hosts that differ
  by a hyphen from a protected one and have years of history, and PyPI dotted/hyphenated twins.

## Limits and open questions

- Hyphen-to-dot needs live ownership data to tell a threat from noise. Until the online `lookup`
  exists, policy should cap its severity.
- Internationalised hosts: punycode labels (`xn--`) carry hyphens that must never be swapped.
  `class-syntax` rejects such variants, but the segmenter should also see the punycode boundary.
- Is intentional-leaning still right for `Package`? On npm a dot-hyphen pair can be a legitimate
  fork. The intent head must learn that from maintainer metadata.

## See also

- [README.md](README.md): families, modes and the kind head.
- [di](di.md), [do](do.md), [sep](sep.md), [hi](hi.md).
- [../networks.md](../networks.md), [../kernel.md](../kernel.md), [../data.md](../data.md),
  [../detection.md](../detection.md).
