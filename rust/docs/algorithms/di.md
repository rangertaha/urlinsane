# di — Dot Insertion

## Summary

| | |
|---|---|
| Family | Token structure |
| Mode | Learned |
| Rust kind | `structure.dot_insert` |
| Intent prior | mixed |
| Classes | `Domain`, `Email` (local part), `Package` (where the registry allows `.`), `Repository` (repo name only), `Username` (where the platform allows `.`) |

A `.` appears in a gap that had no separator. In most classes that is one extra character. In a
`Domain` it is a structural change: it splits a label in two and moves the registrable boundary.

## What it captures

The teacher puts a dot into every interior gap of the varied core and drops the edge positions,
because a leading or trailing dot names nothing: `abc` gives `a.bc` and `ab.c`. On a domain the core
is the registrable label only (the Go splitter keeps the subdomain prefix and the public suffix
out), so `example.com` gives `exa.mple.com`, `ex.ample.com`, and so on.

What that does depends on the class, and that is the whole point of this page:

- **Domain.** `exa.mple.com` is the host `exa` under the registrable domain `mple.com`. Whoever owns
  `mple.com` controls it, and that is not the owner of `example.com`. A dot inserted into the
  subdomain prefix (`ww.w.example.com`) leaves the registrable domain unchanged, so nobody but the
  target's owner can serve it. The first kind of variant is a threat. The second is noise.
- **Email.** `john.smith@gmail.com` and `johnsmith@gmail.com` are one mailbox, because Gmail
  ignores dots in the local part. On most other providers they are two mailboxes. The provider decides.
- **Package.** npm allows `.` in names (`lodash.merge`), so `nodesass` → `node.sass` gives a new,
  registrable name. PyPI normalises `.` with `-` and `_` (PEP 503), so a dot only makes a distinct
  project where there was no separator before. crates.io forbids `.` entirely. In Go module paths a
  dot in the first element makes it a host name, so a dot only belongs in later elements.

Why it fools people: a dot reads as an ordinary separator. In URLs readers check the left side of a
host and not where the registrable domain actually starts.

## The network

Produced by the L4 class **segmenter** and the class **seq2seq**, at `models/class/<class>/segmenter`
and `models/class/<class>/seq2seq`. The segmenter is an instance of the edit-op tagger architecture
with per-gap heads instead of per-position ones:

- input: the separator-stripped **skeleton** `x: (B, L)` chars (L = 256 for `Domain`, 128 otherwise),
  the current gap labels `s: (B, L-1)` over `{none, "-", "_", "."}`, and a kind token;
- `Context` enters as a `(B, 64)` embedding applied by FiLM on every encoder layer. It carries
  registry or provider, class, the target embedding and language/script;
- encoder `H: (B, L, 256)`; each gap is represented by `[H_i ; H_{i+1}] : (B, L-1, 512)`;
- heads: `boundary: (B, L-1)` (is this gap a word boundary), `sep_now: (B, L-1, 4)` (the separator
  the registry would write here), `sep_edit: (B, L-1, 4)` (the separator a variant puts here, given
  the kind token).

For `di`, proposals are gaps where `s = none` and `sep_edit` puts mass on `"."`. The log-prob of a
variant is the sum of its gap log-probs. The class seq2seq covers the case where a dot insertion is
combined with another edit, such as `exa.mpel.com`. No `(algo, lang | layout)` resolution applies:
the kind is language- and layout-free, and only the class and registry key the model.

## Training data

- **L0 teacher:** `rust/corpus/di/_any/<class>.jsonl`. Every interior gap is labelled `"."`
  uniformly. That is a proposal set, not a distribution. The teacher's gaps give the support of the
  distribution. Its weights come from the observed data and the class conventions.
- **L0b observed:** typo-fix pairs where the fix removes a stray period, plus mined lookalike domains
  (new registrations whose registrable part plus subdomain spells a protected label).
- **Conventions:** `sep_now` trains on registry and zone listings only (no variants), so it learns
  that npm writes `lodash.merge` and PyPI writes `zope.interface`.
- **Negatives:** pairs whose registry identities are equal (PyPI `a.b` vs `a-b`), and domain
  insertions that leave the registrable domain unchanged.
- **Weighting:** observed pairs ×4 over teacher pairs. Teacher `Domain` rows are reweighted by
  whether the new registrable domain is a delegable name (not itself a public suffix).

## In the DAG

Generate: `canonicalise` (D) → `split` (D, PSL for `Domain`, `registry:name` for `Package`) →
`segment` (**NN**, segmenter) → `propose` (**NN**, `sep_edit` sampler + class seq2seq) →
`class-syntax` (D: LDH labels of 1–63 chars, npm/PyPI/Go charsets) → `registrable` (D: recompute the
PSL split and drop variants whose registrable domain equals the target's) → `registry-canonicalise`
(D) → `dedupe` (D, by registry identity) → `rank` (**NN**, char LM) → `intent` (**NN**) → `emit` (D).

Detect: `canonicalise` (D) → `split` (D) → `skeleton-key` (D: an exact lookup of the
separator-stripped skeleton in the target index) ∥ `encode` (**NN**) → `ANN retrieve` (**NN**) →
`merge` (D) → `edit-op tagger` + `kind head` (**NN**) → `score` (**NN**) → `intent` (**NN**) →
`equivalence` (D) → `apply-policy` (D) → `emit` (D).

## Detection

The edit-op tagger labels the extra `.` as a `sep_insert(".")` op, and the kind head fires
`structure.dot_insert`. The skeleton key gives exact recall for this kind: every separator-only
variant of a target shares the target's skeleton, so retrieval never depends on the embedding
putting `exa.mple.com` near `example.com`.

Evidence on the finding (and in SARIF `properties`):
`kind`, the gap diff (`gap 3: none → "."`), both registry identities, `canonical_equal`, and for
`Domain` both registrable domains plus `registrable_changed` and `attacker_ownable`. A `Domain` variant
whose registrable domain is unchanged is never a finding. An `Email` variant on a provider that
ignores dots is the same mailbox and is never a finding.

## Evaluation

- Segmenter: gap-label accuracy and boundary F1 on held-out registry names, per class.
- Generation: recall@10 and recall@50 against the teacher test split and the L0b observed set,
  measured after the D filters. The pre-filter invalid rate is a model-quality metric of its own.
- Kind head: per-kind F1 for `structure.dot_insert`, and its confusion with `structure.separator`.
- Gold set: `Domain` positives where the new registrable domain was actually registered; hard
  negatives: legitimate dotted npm names whose undotted form is an unrelated popular package,
  Gmail dot-variants, and same-registrable subdomain insertions.

## Limits and open questions

- Ownability depends on the live zone. A delegable suffix is not proof that the domain is
  registered. The online `lookup` (later) closes that gap.
- Should the provider rules for `Email` (Gmail-style dot folding) live in `canonicalise` or in a
  provider table owned by the `Email` class?
- The kind is language-free, so the corpus path uses `_any` (see the
  [corpus path convention](README.md#corpus-paths)). The segmenter pools all languages and gets language from `Context`.
- The teacher never inserts into the subdomain prefix. Those variants are only learned from observed data.

## See also

- [README.md](README.md): families, modes and the kind head.
- [do](do.md), [dhs](dhs.md), [sep](sep.md): the other dot and separator kinds.
- [../networks.md](../networks.md), [../kernel.md](../kernel.md), [../data.md](../data.md),
  [../detection.md](../detection.md).
