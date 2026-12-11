# dhs — Dot Hyphen Substitution

## Summary

| | |
|---|---|
| Family | Token structure |
| Mode | Open |
| Rust kind | `structure.dot_hyphen` |
| Intent prior | intentional-leaning |
| Classes | `Domain` (whole host), `Package` (npm, Go module paths; a no-op on PyPI, invalid on crates.io), `Repository`, `Username` (where `.` is allowed) |
| Network | trunk parse heads (gap head) + class editor, structure level (relabel an edge separator); no expert. Both directions. |

A `.` becomes a `-`, or a `-` becomes a `.`. The teacher does it one position at a time and then all
positions at once, in both directions.

## What it captures

- **Domain, dot to hyphen.** `login.example.com` → `login-example.com`. The reader still sees
  "login" and "example", but the registrable domain is now `login-example.com`, which anyone can
  register. This is the classic phishing construction, and why the prior is intentional.
- **Domain, hyphen to dot.** `my-bank.com` → `my.bank.com` moves the registrable domain to
  `bank.com`. It is only a threat when the attacker controls `bank.com`, which is rare, so most
  hyphen-to-dot domain variants are dropped as not ownable. Inside the suffix, `example.co.uk` →
  `example-co.uk` is a direct `.uk` registration and is ownable.
- **Package.** On npm `socket.io-client`-style names flip into distinct names. On PyPI, PEP 503
  folds `[-_.]+` to `-`, so `dhs` yields no distinct PyPI package. crates.io forbids `.`. In a Go
  module path only elements after the host vary: `github.com/acme/foo.go` →
  `github.com/acme/foo-go` is a different module.

Why it fools people: dots and hyphens both read as "separator", and readers parse a host left to
right without finding the registrable boundary. The keys are far apart, so an accidental swap is
unlikely; most observed `dhs` domains were built on purpose.

## Walkthrough

**Go test case** (`internal/plugins/variant/dhs/dhs_test.go`):

```go
// dot and hyphen swapped for one another.
func TestGeneratesKnownVariants(t *testing.T) {
	got := dhs.Spec().Gen("a.b-c")
	want := []string{"a-b-c", "a.b.c"}
```

It is a subset check (`varianttest.Missing`). Each direction runs on its own (each position, then
all), so the mixed swap `a-b.c` is not a teacher output; the editor may learn it. The same file
requires that generate never returns its input (`a.b-c`, `example`, `example.com`), never returns a
duplicate, and returns nothing for `""`. No fixtures are used.

**Parse.** `a.b-c` has three leaves with edges `.` and `-`; `login.paypal.com` is a whole host:

```
NAME                       HOST login.paypal.com
├─ WORD a                  ├─ SUBDOMAIN login
├─ WORD b   (sep ".")      └─ REGISTRABLE
└─ WORD c   (sep "-")         ├─ LABEL
                              │  └─ CORE paypal
                              └─ SUFFIX com
```

**Typo direction.** The Go outputs are training targets: `relabel edge a–b "." → "-"` and
`relabel edge b–c "-" → "."`. For `login.paypal.com` the editor favours the edge that makes an
ownable name (illustrative): `login-paypal.com` −0.7 (`SUBDOMAIN`·`CORE` edge, new registrable),
`login.paypal-com` −6.5 (invalid suffix, dropped by `registrable`).

**Correction direction.** `a-b-c` → `<structure.dot_hyphen> a.b-c`: kind token first, then the
restored edge. For the squat `login-paypal.com` the trie-constrained beam ends on the protected host:
`<structure.dot_hyphen> login.paypal.com` (or `paypal.com` when only the registrable is protected).

**Detect** (illustrative):

```
candidate  login-paypal.com       target  login.paypal.com (protected, Domain)
kind       structure.dot_hyphen   direction dot_to_hyphen
tree diff  relabel edge SUBDOMAIN "login" – CORE "paypal": "." → "-"; labels merged
log P      correct −0.3   forward −0.7
evidence   registrable_changed: yes   attacker_ownable: yes   intent 0.91
```

## The network

In the **name tree** ([../tokenizer.md#the-name-tree](../tokenizer.md#the-name-tree)) a `dhs` edit
**relabels the separator on an edge between sibling leaves**. On a `Domain` that edge may be a label
boundary, so dot-to-hyphen also merges two label nodes and hyphen-to-dot splits one. Per class (see
[../networks.md](../networks.md)):

- **Trunk parse heads** (`models/class/<class>/trunk`): gap, role and arc heads build the tree; PSL
  boundary features and [lexicon](../lexicon.md) gazetteer matches (`SUBDOMAIN`, `WORD`) are
  inputs for `Domain`.
- **Editor** (`models/class/<class>/editor`). At the **structure level** the decoder emits
  `<direction> <kind>`, then `relabel EDGE "." → "-"` (or the reverse). Context does the heavy
  lifting: on PyPI it learns that relabels among `{-, _, .}` are worthless, because those targets
  are filtered out of training; on `Domain` it learns that the `SUBDOMAIN`·`CORE` edge at the
  prefix/registrable boundary is the high-value one. The **leaf level** and experts handle combined
  edits.

**Typo direction.** Sample edges and flip each one's separator.

**Correction direction.** The decoder emits `structure.dot_hyphen`, then restores the edge. The
hypothesis is re-split on the PSL, so the intended host's registrable domain is the one checked
against the trie. No `(algo, lang | layout)` resolution applies.

## Lexicon

What this kind reads from and adds to the [lexicon](../lexicon.md), always through the class's
view ([scoped by class](../lexicon.md#scoped-by-class)):

- **Gazetteer roles read:** `SUBDOMAIN`, `SUFFIX`, `WORD`.
- **Slot:** Open, over gaps.
- **Existence check:** against the class's existence role ([existence by class](../lexicon.md#existence-by-class)); a correction to a name that does not exist is discarded.
- **Facts used:** Existence of the resulting registrable name.
- **Adds back:** Confirmed squats as existence entries.

## Training data

- **L0 teacher:** `rust/corpus/dhs/_any/<class>.jsonl`. In the default `"scope": "label"` the
  teacher never produces `login-example.com`. `datasets corpus --whole-host` rows
  (`"scope": "host"`) swap separators across the full host, subdomain labels included.
- **Both directions:** teacher pairs are typo examples and, flipped, correction examples.
- **L0b observed:** phishing-feed and certificate-transparency hosts of the form
  `<word>-<protected>.<tld>` matching a protected host with one dot swapped: correction pairs
  natively, and the main positives.
- **Negatives:** PyPI pairs with equal PEP 503 identity, crates pairs the syntax check rejects, and
  hyphen-to-dot variants whose new registrable domain has an unrelated long-standing owner.
- **Weighting:** observed ×4. Teacher `Package` rows on PyPI are `canonical_equal` negatives only.

## In the DAG

Generate: `canonicalise` (D) → `split` (D) → `tokenize + tag` (**NN**) → `structure permute`
(**NN**, editor: relabel an edge) → [per template] `lexical kinds` (**NN**) → `reassemble` (D) →
`class-syntax` (D) → `registrable` (D: recompute the PSL split, flag `attacker_ownable`) →
`registry-canonicalise` (D) → `dedupe` (D) → `exists` (D: [lexicon](../lexicon.md) lookup,
registered or not) → `intent` (**NN**) → `emit` (D).

Detect: `canonicalise` (D) → `split` (D) → `tokenize + tag` (**NN**) → `correct` (**NN**, editor,
protected-name trie) ∥ `skeleton-key` (D) ∥ `encode` (**NN**) → `ANN retrieve` (**NN**) → `merge` (D) →
`forward-check` (**NN**, typo) → `align` (**NN**) → `tree-diff` (D) → `equivalence` (D) → `intent`
(**NN**) → `metadata` (D) → `apply-policy` (D) → `emit` (D).

## Detection

The trie-constrained correction beam returns the target with `structure.dot_hyphen`. On `Package`
pairs it may also return `structure.separator` for the same target; both are kept, and `Domain`
findings name the more specific kind. The **separator skeleton key** is the exact backstop for
separator-only variants, with ANN retrieval for combined edits.

Evidence: `kind`, the direction, the gap diff, the tree diff (the edge, the roles either side, any
label merge or split), correction and forward log-probs, registry identities and `canonical_equal`,
and for `Domain` the registrable domains, `registrable_changed`, `attacker_ownable` and the boundary
class of the swapped gap. A PyPI candidate equal to its target under PEP 503 is never a finding. The evidence cites the matching [pattern](../networks.md#the-core-types) when one exists (`.` → `-` between two labels, structure level).

## Evaluation

- **Typo:** hit-rate@10 on held-out `<word>-<protected>` phishing hosts; teacher-variant recovery
  per scope; the pre-filter rate of PEP 503-equivalent proposals (should approach zero).
- **Correction:** top-1 and top-5 intended host and kind on observed CT-log pairs and known squats;
  `structure.dot_hyphen` and `structure.separator` reported jointly and separately.
- **Beam vs backstop:** recall from the trie beam, the skeleton key, and combined.
- Gold set: CT-log phishing hosts as positives. Hard negatives: company hosts one hyphen from a
  protected one with years of history, and PyPI dotted/hyphenated twins.

## Limits and open questions

- Hyphen-to-dot needs live ownership data to tell a threat from noise. Until the online `lookup`
  exists, policy should cap its severity.
- Punycode labels (`xn--`) carry hyphens that must never be swapped. `class-syntax` rejects such
  variants, and the parse should mark the punycode boundary.
- Is intentional-leaning right for `Package`? On npm a dot-hyphen pair can be a legitimate fork; the
  intent head must learn that from maintainer metadata.

## See also

- [README.md](README.md): the two directions, decoding modes and detection.
- [di](di.md), [do](do.md), [sep](sep.md), [hi](hi.md).
- [../tokenizer.md](../tokenizer.md), [../lexicon.md](../lexicon.md): the name tree and known tokens.
- [../networks.md](../networks.md), [../kernel.md](../kernel.md),
  [../data.md](../data.md#the-go-teacher), [../detection.md](../detection.md).
