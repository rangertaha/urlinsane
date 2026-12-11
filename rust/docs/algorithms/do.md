# do — Dot Omission

## Summary

| | |
|---|---|
| Family | Token structure |
| Mode | Learned |
| Rust kind | `structure.dot_omit` |
| Intent prior | accidental-leaning |
| Classes | `Domain` (whole host, see below), `Email` (local part), `Package` (npm, PyPI, Go module paths, Maven), `Repository` (repo name) |

A `.` is dropped from a gap, which joins the two tokens around it. The teacher drops one dot at a
time and then all of them at once: `a.b.c` gives `ab.c`, `a.bc` and `abc`.

## What it captures

- **Domain.** The well-known shape is `www.example.com` → `wwwexample.com`. The reader skipped one
  keystroke. The result is a new registrable domain, so an attacker can own it. Dropping a dot inside
  the subdomain prefix (`mail.corp.example.com` → `mailcorp.example.com`) leaves the registrable
  domain unchanged, so it cannot be squatted. Dropping a dot inside the public suffix depends on the
  suffix list. `example.co.uk` → `example.couk` names a TLD that does not exist. But `example.com.au`
  → `examplecom.au` is a direct `.au` registration, and an attacker can own that.
- **Email.** `j.smith@corp.com` → `jsmith@corp.com`. On providers that fold dots this is the same
  mailbox. Elsewhere it is a different mailbox, possibly a different person.
- **Package.** npm `lodash.merge` → `lodashmerge` makes a distinct, registrable name. On PyPI
  `zope.interface` → `zopeinterface` is distinct, while `zope.interface` → `zope-interface` is *not*
  (PEP 503). That is [sep](sep.md), and it is a no-op. In a Go module path, dropping the dot of the
  host element (`github.com/x/y` → `githubcom/x/y`) is not a module at all. In Maven, dropping a dot in
  a `groupId` changes the namespace, and that belongs to [nsc](nsc.md).

Why it fools people: run-together names read naturally (`wwwexample`), and nobody types
separators they are not sure of.

## The network

L4 class **segmenter** (`models/class/<class>/segmenter`) plus the class **seq2seq**. The segmenter
reads the separator-stripped skeleton `x: (B, L)` (L = 256 for `Domain`, 128 otherwise) and the
current gap labels `s: (B, L-1)` over `{none, "-", "_", "."}`. `Context` is a `(B, 64)` FiLM
embedding carrying class, registry or provider, and the target embedding. Its heads are
`boundary: (B, L-1)`, `sep_now: (B, L-1, 4)` and `sep_edit: (B, L-1, 4)`, the last conditioned on a
kind token.

For `do`, proposals are gaps where `s = "."` and `sep_edit` puts mass on `none`. Several omissions in
one variant are scored as the sum of their gap log-probs. That keeps the all-dots-dropped variant
(`abc`) in the same distribution, and usually less likely. For `Domain` the segmenter sees the
**whole host**, prefix and suffix included, with the PSL boundary given as an extra input feature
`(B, L-1, 2)` (gap at the registrable/suffix boundary, gap at the prefix/registrable boundary). That
is how it learns that the `www.` dot is the one people drop. No `(algo, lang | layout)` resolution
applies.

## Training data

- **L0 teacher:** `rust/corpus/do/_any/<class>.jsonl`. The Go splitter hands the teacher only the
  registrable label of a domain, which has no dots. So the teacher yields almost nothing for
  `Domain`, and its rows mostly come from dotted package names, emails and repo names.
- **Domain gap filler:** a D augmentation runs the same omission over whole hosts from the protected
  domain list. It is labelled `source = generated` and carries a lower weight than teacher rows.
- **L0b observed:** typo-fix pairs that restore a missing period, plus observed `www`-joined
  registrations (`wwwbank.com` style) mined from zone files or new-registration feeds.
- **Negatives:** omissions that keep the registrable domain, omissions inside a public suffix that
  yield no delegable name, and PyPI pairs that are PEP 503 identical.
- **Weighting:** observed ×4. `www`-boundary rows get no special weight: the network should learn
  that prior from the observed rows.

## In the DAG

Generate: `canonicalise` (D) → `split` (D) → `segment` (**NN**) → `propose` (**NN**, `sep_edit`
sampler + class seq2seq) → `class-syntax` (D) → `registrable` (D: recompute the PSL split, drop
variants whose registrable domain is unchanged, drop variants whose new suffix is not in the PSL or
the root zone) → `registry-canonicalise` (D) → `dedupe` (D) → `rank` (**NN**, char LM) → `intent`
(**NN**) → `emit` (D).

Detect: `canonicalise` (D) → `split` (D) → `skeleton-key` (D) ∥ `encode` → `ANN retrieve` (**NN**)
→ `merge` (D) → `edit-op tagger` + `kind head` (**NN**) → `score` (**NN**) → `intent` (**NN**) →
`equivalence` (D) → `apply-policy` (D) → `emit` (D).

## Detection

The candidate is missing a separator the target has. The tagger emits `sep_delete(".")` and the kind
head fires `structure.dot_omit`. When every separator is gone, it also fires `structure.separator`,
because the teacher's `sep` includes the no-separator rejoin. Both labels are kept: the kind head is
multi-label. The skeleton key retrieves the target exactly, because the skeletons are equal.

Evidence: `kind`, the gap diff (`gap 2: "." → none`), registry identities and `canonical_equal`, and
for `Domain` the registrable domains of both, `registrable_changed`, `attacker_ownable`, and which
PSL boundary the omitted dot sat on (`prefix`, `suffix`, `interior`). A candidate whose registry
identity equals the target's is the target, and it is dropped as an exact match, as detection.md
requires.

## Evaluation

- Segmenter gap accuracy, measured separately on gaps at PSL boundaries.
- Generation recall@10 against observed `www`-joined registrations. This is the case that matters
  most for `Domain`, and the teacher never produces it.
- Kind head F1 for `structure.dot_omit` and its overlap rate with `structure.separator` on the
  all-dropped variants.
- Gold set: observed `www`-joined phishing domains as positives. Hard negatives: legitimate
  run-together names that share a skeleton with a dotted popular name, and PyPI dotted names whose
  `-` form is the same project.

## Limits and open questions

- The teacher's domain blind spot makes the augmentation operator load-bearing. Should the Go
  `datasets corpus` export grow a whole-host mode? It is additive, so allowed. Or should the gap stay
  on the Rust side?
- Whether a new suffix is real needs the root zone as well as the PSL. Private PSL sections
  (`github.io`) make some omissions ownable by anyone with an account.
- Accidental-leaning describes the slip, not the registration. A `wwwbank.com` registered last week
  with a parked page is intentional, and that call is the intent head's, from context.

## See also

- [README.md](README.md): families, modes and the kind head.
- [di](di.md), [dhs](dhs.md), [ho](ho.md), [sep](sep.md).
- [../networks.md](../networks.md), [../kernel.md](../kernel.md), [../data.md](../data.md),
  [../detection.md](../detection.md).
