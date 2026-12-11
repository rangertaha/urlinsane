# do — Dot Omission

## Summary

| | |
|---|---|
| Family | Token structure |
| Mode | Open |
| Rust kind | `structure.dot_omit` |
| Intent prior | accidental-leaning |
| Classes | `Domain` (whole host), `Email` (local part), `Package` (npm, PyPI, Go module paths, Maven), `Repository` (repo name) |
| Network | trunk parse heads (gap head) + class editor, structure level (merge two labels); no expert. Both directions. |

A `.` is dropped from a gap, which joins the two tokens around it. The teacher drops one dot at a
time and then all of them at once.

## What it captures

- **Domain.** The well-known shape is `www.example.com` → `wwwexample.com`: one skipped keystroke,
  and the result is a new registrable domain an attacker can own. Dropping a dot inside the
  subdomain prefix (`mail.corp.example.com` → `mailcorp.example.com`) leaves the registrable domain
  unchanged, so it cannot be squatted. Inside the public suffix it depends on the PSL:
  `example.co.uk` → `example.couk` names no TLD, but `example.com.au` → `examplecom.au` is a direct
  `.au` registration and is ownable.
- **Email.** `j.smith@corp.com` → `jsmith@corp.com`: the same mailbox on dot-folding providers, a
  different one elsewhere.
- **Package.** npm `lodash.merge` → `lodashmerge` is distinct. On PyPI `zope.interface` →
  `zopeinterface` is distinct, while `zope-interface` is the *same* project (PEP 503; that is
  [sep](sep.md), and a no-op). Dropping the host dot of a Go module path is not a module. In Maven a
  dropped `groupId` dot changes the namespace, which belongs to [nsc](nsc.md).

Why it fools people: run-together names read naturally (`wwwexample`), and nobody types separators
they are not sure of.

## Walkthrough

**Go test case** (`internal/plugins/variant/do/do_test.go`):

```go
// each dot removed, and all of them.
func TestGeneratesKnownVariants(t *testing.T) {
	got := do.Spec().Gen("a.b.c")
	want := []string{"ab.c", "a.bc", "abc"}
```

It is a subset check (`varianttest.Missing`), so Go may emit more. The same file requires that
generate never returns its input (`a.b.c`, `example`, `example.com`), never returns a duplicate, and
returns nothing for `""`. No fixtures are used.

**Parse.** `a.b.c` as a generic name has three leaves joined by `.` edges; `www.paypal.com` is a
whole host:

```
NAME                       HOST www.paypal.com
├─ WORD a                  ├─ SUBDOMAIN www
├─ WORD b   (sep ".")      └─ REGISTRABLE
└─ WORD c   (sep ".")         ├─ LABEL
                              │  └─ CORE paypal
                              └─ SUFFIX com
```

**Typo direction.** The Go outputs are training targets: `merge a+b`, `merge b+c`, and both merges.
For `www.paypal.com` the editor ranks merges by where they fall (illustrative):
`wwwpaypal.com` −0.9 (the `SUBDOMAIN`·`CORE` edge), `www.paypalcom` −5.8 (dropped later: `paypalcom`
has no suffix). The teacher's label scope never sees the `www.` dot; the `--whole-host` rows do.

**Correction direction.** `ab.c` → `<structure.dot_omit> a.b.c`: kind token first, then the merged
label split back. For the squat `wwwpaypal.com`, the trie-constrained beam ends on the protected
host: `<structure.dot_omit> www.paypal.com`.

**Detect** (illustrative):

```
candidate  wwwpaypal.com          target  www.paypal.com (protected, Domain)
kind       structure.dot_omit
tree diff  merge SUBDOMAIN "www" + LABEL CORE "paypal"; REGISTRABLE paypal.com → wwwpaypal.com
log P      correct −0.2   forward −0.9
evidence   boundary: prefix   registrable_changed: yes   attacker_ownable: yes   intent 0.62
```

## The network

In the **name tree** ([../tokenizer.md#the-name-tree](../tokenizer.md#the-name-tree)) a `do`
variant **merges two label nodes** into one, which may become the `REGISTRABLE` node. It is a
structure-level edit. Per class (see [../networks.md](../networks.md)):

- **Trunk parse heads** (`models/class/<class>/trunk`): the gap head, role head and arc head build
  the tree. For `Domain` the trunk sees the **whole host**, prefix and suffix included, with PSL
  boundary features `(B, L-1, 2)` (registrable/suffix gap, prefix/registrable gap). `SUBDOMAIN`
  and `WORD` gazetteer matches from the [lexicon](../lexicon.md) split `wwwpaypal` back into parts.
- **Editor** (`models/class/<class>/editor`). At the **structure level** the decoder emits
  `<direction> <kind>`, then `merge LABEL LABEL` edits. From the roles it learns that a
  `SUBDOMAIN`·`CORE` merge at `www.` is the common one and that a merge inside `SUFFIX` is rarely
  delegable. The **leaf level** and the lexical experts handle combined edits.

**Typo direction.** Sample one or more merges. The all-dropped variant is in the same distribution
and usually less likely.

**Correction direction.** The decoder emits `structure.dot_omit`, then splits a label back, with the
gap head placing the `"."`. Restoring a dot can move the registrable boundary, so `split` is
recomputed on each hypothesis. No `(algo, lang | layout)` resolution applies.

## Lexicon

What this kind reads from and adds to the [lexicon](../lexicon.md), always through the class's
view ([scoped by class](../lexicon.md#scoped-by-class)):

- **Gazetteer roles read:** `SUBDOMAIN` (especially `www`), `SUFFIX`, `WORD`.
- **Slot:** Open, over gaps.
- **Existence check:** against the class's existence role ([existence by class](../lexicon.md#existence-by-class)); a correction to a name that does not exist is discarded.
- **Facts used:** Existence of the merged registrable name.
- **Adds back:** Confirmed `www`-merge squats as `DOMAIN` entries.

## Training data

- **L0 teacher:** `rust/corpus/do/_any/<class>.jsonl`. In the default `"scope": "label"` the teacher
  sees only the registrable label, which has no dots, so it yields almost nothing for `Domain`.
  `datasets corpus --whole-host` rows (`"scope": "host"`) drop dots across the full host, `www.`
  and suffix gaps included. Non-domain rows come from dotted package names, emails and repo names.
- **Both directions:** teacher pairs are typo examples and, flipped, correction examples; parsed,
  they are structure edits (two labels → one).
- **L0b observed:** typo-fix pairs that restore a missing period, plus `www`-joined registrations
  (`wwwbank.com` style) mined from zone files and new-registration feeds, paired with their target.
- **Negatives:** omissions that keep the registrable domain, omissions inside a suffix that yield no
  delegable name, and PEP 503-identical PyPI pairs.
- **Weighting:** observed ×4. `www`-boundary rows get no special weight; the prior comes from data.

## In the DAG

Generate: `canonicalise` (D) → `split` (D) → `tokenize + tag` (**NN**) → `structure permute`
(**NN**, editor: merge label nodes) → [per template] `lexical kinds` (**NN**) → `reassemble` (D) →
`class-syntax` (D) → `registrable` (D: drop variants whose registrable domain is unchanged or whose
new suffix is not in the PSL or root zone) → `registry-canonicalise` (D) → `dedupe` (D) → `exists`
(D: [lexicon](../lexicon.md) lookup, registered or not) → `intent` (**NN**) → `emit` (D).

Detect: `canonicalise` (D) → `split` (D) → `tokenize + tag` (**NN**) → `correct` (**NN**, editor,
protected-name trie) ∥ `skeleton-key` (D) ∥ `encode` (**NN**) → `ANN retrieve` (**NN**) → `merge` (D) →
`forward-check` (**NN**, typo) → `align` (**NN**) → `tree-diff` (D) → `equivalence` (D) → `intent`
(**NN**) → `metadata` (D) → `apply-policy` (D) → `emit` (D).

## Detection

The trie-constrained correction beam splits the merged label and returns `structure.dot_omit`. When
every separator is gone it also returns `structure.separator` for the same target on the classes
`sep` covers (not `Domain`), because the teacher's `sep` includes the no-separator rejoin; both
hypotheses keep their log-probs. The
**separator skeleton key** is the backstop: candidate and target share a skeleton. The forward check
scores the omission in the typo direction.

Evidence: `kind` (every hypothesis), the gap diff, the tree diff, correction and forward log-probs,
registry identities and `canonical_equal`, and for `Domain` both registrable domains,
`registrable_changed`, `attacker_ownable`, and the PSL boundary the dot sat on (`prefix`, `suffix`,
`interior`). A candidate whose registry identity equals the target's is the target. The evidence cites the matching [pattern](../networks.md#the-core-types) when one exists (a `.` dropped between two labels, structure level).

## Evaluation

- **Typo:** hit-rate@10 against observed `www`-joined registrations (the case that matters most for
  `Domain`); teacher-variant recovery on held-out `scope: host` and `scope: label` rows separately.
- **Correction:** top-1 and top-5 intended name and kind on observed pairs and known `www`-joined
  phishing domains; gap accuracy at PSL boundaries.
- **Beam vs backstop:** recall from the trie beam, the skeleton key, and combined.
- Gold set: observed `www`-joined phishing domains as positives. Hard negatives: run-together names
  sharing a skeleton with a dotted popular name, and PyPI dotted names whose `-` form is the same
  project.

## Limits and open questions

- Whether a new suffix is real needs the root zone as well as the PSL. Private PSL sections
  (`github.io`) make some omissions ownable by anyone with an account.
- Accidental-leaning describes the slip, not the registration. A `wwwbank.com` registered last week
  with a parked page is intentional; the intent head decides from context.
- How much `scope: host` data to mix with `scope: label` data per class is measured by
  teacher-variant recovery per scope.

## See also

- [README.md](README.md): the two directions, decoding modes and detection.
- [di](di.md), [dhs](dhs.md), [ho](ho.md), [sep](sep.md).
- [../tokenizer.md](../tokenizer.md), [../lexicon.md](../lexicon.md): the name tree and known tokens.
- [../networks.md](../networks.md), [../kernel.md](../kernel.md),
  [../data.md](../data.md#the-go-teacher), [../detection.md](../detection.md).
