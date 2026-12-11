# tld — Wrong TLD

## Summary

- **Family:** Domain structure.
- **Mode:** Constrained.
- **Rust kind:** `domain.suffix_swap`.
- **Intent prior:** intentional.
- **Classes:** `Domain` only.
- **Networks:** the `Domain` trunk's parse heads build the name tree (suffix from the PSL split); the
  `Domain` **editor** substitutes the `SUFFIX` at the structure level and decodes it through the
  trie `models/class/Domain/vocab/domain.suffix_swap` (the PSL ICANN suffixes). Both directions.

`tld` is the one kind that replaces the public suffix wholesale. Every character-level kind keeps
the suffix byte for byte; [sld](sld.md) changes only the second label inside the same ccTLD, and
[tli](tli.md) and [fsd](fsd.md) keep the target intact and push it down a level.
`identity.expired_domain` ([coverage.md](../coverage.md#new-levels-identity-and-generative)) is the
opposite case: the string is unchanged and the domain itself is re-registered, so it is not `tld`.

## What it captures

The registrable label kept, the suffix replaced, any subdomain prefix kept:
`paypal.com` → `paypal.co`, `paypal.cm`, `paypal.net`, `paypal.de`, `paypal.co.uk`;
`www.bbc.co.uk` → `www.bbc.com`. Nothing in the brand is misspelled. Users remember brands, not
suffixes, and a reader checking the leftmost part of the name sees exactly what they expect. Some
suffixes sit one keystroke from `.com` (`.co`, `.cm`, `.om`), so a few of these are also slips.

The Go teacher (`internal/plugins/variant/tld`) swaps in every entry of the compiled-in public
suffix list (`datasets.TLD`: ICANN **and** private sections, wildcard rules dropped, exception
markers stripped, about 8.6k entries) and drops the identity. Every suffix gets equal weight.

## Walkthrough

**Go test case.** From `internal/plugins/variant/tld/tld_test.go`:

```go
// the public suffix replaced by every other known suffix.
func TestGeneratesKnownVariants(t *testing.T) {
	got := tld.Spec([]string{"com", "net", "co.uk"}).Gen("example.com")
	want := []string{"example.net", "example.co.uk"}
```

A subset check (`varianttest.Missing`). The suffix list is passed inline (no fixture); swapping in
`com` would rebuild the input, which `TestNeverReturnsItsInput` forbids. The other tests are rules
Rust keeps: no duplicates, nothing for an empty name.

**Parse.** The test input and a realistic target:

```
example.com                     paypal.com
HOST                            HOST
└─ REGISTRABLE                  └─ REGISTRABLE
   ├─ LABEL                        ├─ LABEL
   │  └─ CORE  example             │  └─ CORE  paypal
   └─ SUFFIX                       └─ SUFFIX
      └─ TLD  com                     └─ TLD  com
```

**Typo direction.** The editor's structure level substitutes `SUFFIX` with a same-role token; the
leaf level decodes it through the ICANN trie. With the test's three-entry list the trie holds
`net` and `co.uk` besides the identity, so the two Go `want` outputs are the only possible outputs
and both are training targets. For `paypal.com` over the full PSL (illustrative log-probs):

```
paypal.co      −1.0   one key from .com
paypal.cm      −1.4
paypal.net     −1.7
paypal.de      −2.6   (higher with a German audience in Context)
paypal.museum  −9.8   (teacher: same weight as .co)
```

**Correction direction.** `example.net` → `<domain.suffix_swap> example.com`: the core is copied and
the intended suffix is decoded through the **protected-name trie**, so only a protected name can come
out. The same for a squat: given `paypal.co`, the editor emits the kind token, copies `paypal`, and
the trie allows only `paypal.com`. Open correction (no protected trie) decodes the suffix through the
ICANN trie instead and returns a ranked list (`paypal.com`, `paypal.co.uk`, ...).

**Detect** (illustrative):

```
candidate   paypal.co
target      paypal.com            kind domain.suffix_swap
tree diff   replace SUFFIX "com" → "co"
log-probs   correct −0.1   forward −1.0
intent      0.88 (open ccTLD, low cost; registrant differs from target)
```

## The network

**Parse.** The deterministic PSL split (the kernel's canonicalisation, punycode included) gives
`SUBDOMAIN`, `CORE` and `SUFFIX`; the parse heads respect those boundaries. In the
[name tree](../tokenizer.md#the-name-tree) this kind replaces the `SUFFIX` subtree.

**Structure level.** The `Domain` editor (`models/class/Domain/editor`) proposes a **same-role
substitution** of `SUFFIX`. In the correction direction it marks the `SUFFIX` as the part to
restore.

**Leaf level.** Typo direction, `P(variant | name, domain.suffix_swap, context)`: the editor copies
the prefix and core and decodes the suffix through the ICANN trie, so it can only emit real
suffixes. Its probabilities do the ranking the teacher lacks: audience language makes ccTLDs likely,
`.cm` and `.co` sit near `.com`, cheap open suffixes beat restricted ones. Correction direction,
`P(kind, intended | observed, context)`: kind token first, then the intended name.

**Vocabulary.** The PSL ICANN section, versioned data refreshed by a collector and frozen into the
bundle. `exhaustive` walks every suffix with network scores.
The trie is a query over the [lexicon](../lexicon.md) (`SUFFIX where fact.section = 'icann'`), and its
result hash is frozen into the bundle. Each generated variant is also checked against the lexicon's
existence roles (`DOMAIN`) and marked `registered` or `unregistered`; a correction to a name that
does not exist is discarded.

**Context.** Target embedding (a global brand versus a local business); language and script (the
audience's ccTLDs). **Suffix facts** are lexicon facts joined into `Context` per trie entry:
popularity, cost
band, open or restricted registration (`.bank`, `.gov`, eligibility-only ccTLDs), country and
script, IDN or not, keyboard and visual distance from the target's suffix, and abuse rate (later,
L5 lookups).

## Lexicon

What this kind reads from and adds to the [lexicon](../lexicon.md), always through the class's
view ([scoped by class](../lexicon.md#scoped-by-class)):

- **Gazetteer roles read:** `SUFFIX` and `CORE`.
- **Slot:** Constrained: `SUFFIX where fact.section = 'icann'`.
- **Existence check:** against the class's existence role ([existence by class](../lexicon.md#existence-by-class)); a correction to a name that does not exist is discarded.
- **Facts used:** Registration cost, open or restricted registration, and abuse rate per suffix.
- **Adds back:** Registered swaps found by lookups, as `DOMAIN` entries; suffix abuse facts updated.

## Training data

- **L0 teacher.** `rust/corpus/tld/_any/domain.jsonl`. Typo, correction (flipped) and structure
  pairs. Uniform, so low weight. Rows whose new suffix is in the PSL private section are outside the
  ICANN trie; they are relabelled `domain.delegated` ([fsd](fsd.md)) or dropped.
- **Real positives** (`source = real`): lookalike registrations under other suffixes from CT logs,
  zone files where available, and phishing feeds. Both directions, upweighted.
- **Negatives.** Defensive registrations owned by the target (`google.de`, `bbc.com` for
  `bbc.co.uk`), found by shared registrant, nameservers or redirect. Intent-head negatives, not
  unlikelihood targets: the suffix choice was realistic.
- **Feedback.** L5 lookups write `variant ->checked_by-> lookup` records back to L1 for the next
  retrain; uncertain mid-ranked suffixes are looked up first (active learning, see
  [../orchestration.md](../orchestration.md)).
- **Splits.** By target, and by time (train on registrations before T, test after).

## In the DAG

Generate: canonicalise (**D**) → PSL split (**D**) → parse heads (**NN**) → editor, structure level:
substitute `SUFFIX` (**NN**) → join suffix facts (**D**) → editor, leaf level, suffix through the
ICANN trie (**NN**) → reassemble, registry-identity filter, dedupe (**D**) → intent head (**NN**) →
emit (**D**).

Detect: canonicalise (**D**) → PSL split (**D**) → parse heads (**NN**) → editor correction beam over
the protected-name trie (**NN**) → backstop: ANN retrieval over the core (**NN**) and core under any
suffix (**D**) → editor forward check (**NN**) → tree diff, suffix facts, ownership and lookup join
(**D**) → intent head (**NN**) → merge, score, apply-policy, emit (**D**).

## Detection

The correction beam returns `(target, kind, log-prob)`. The backstop key **core under any suffix**
looks the PSL core up exactly against protected cores, whatever the suffix; the variant is defined by
structure, so this lookup is cheap and exact. The forward check scores the pair in the typo
direction. A different core as well (`paypa1.de`) adds the character kind token.

Overlap with [tli](tli.md) is real: `example.com.br` is both a swap to `com.br` and an appended `br`.
Correction emits both kind tokens with their probabilities, and both go in the evidence.

Evidence: target, both suffixes, the tree diff, suffix facts (cost band, open or restricted, country,
abuse rate), correction and forward log-probs, and after L5, resolution, registration date,
registrant match and certificate issuance. In SARIF these go in `properties`. The evidence cites the matching [pattern](../networks.md#the-core-types) when one exists (`.com → .co`, structure level).

## Evaluation

- **Typo hit-rate@N** (N = 20, 100): real lookalike registrations in the top N, time-split.
- **Correction top-1** to the protected name with kind `domain.suffix_swap`.
- **Oracle coverage:** the top N covers the suffixes of known lookalikes; `exhaustive` equals the
  teacher's ICANN-suffix rows for the same PSL version (a test).
- **Teacher rules as tests:** never the input, no duplicates, nothing for an empty name.
- **NDCG@100** against observed abuse counts per suffix; confusion against `domain.level_squat` and
  `domain.sld_swap`; false-positive rate on owner-held defensive registrations.
- Gold-set cases: `paypal.co`, `paypal.cm`; negatives `bbc.com` for `bbc.co.uk` (same owner),
  `google.de`.

## Limits and open questions

- Ownership is what separates a defence from an attack, and before L5 it is only an allowlist.
- The suffix facts (prices, abuse rates) are `lex_fact` rows on the `SUFFIX` entries in `lex`
  ([lexicon](../lexicon.md#schema)), refreshed by the PSL collector; which sources give prices
  and abuse rates is still open.
- A near-suffix that is not a real suffix (`.con`) cannot come out of the trie. It is a leaf edit on
  the suffix; should open decoding be allowed there?
- When both `tld` and `tli` explain a name, does generate keep one kind? (README open question.)

## See also

- [README.md](README.md): the two directions, decoding modes and families.
- [sld](sld.md), [si](si.md), [tli](tli.md), [fsd](fsd.md): the other domain structure kinds.
- [../tokenizer.md](../tokenizer.md): `SUFFIX` role, the name tree, structure permutations.
- [../lexicon.md](../lexicon.md): the tag database the tries and facts are queries over.
- [../networks.md](../networks.md): the trunk and its heads, the editor, trie decoding.
- [../data.md](../data.md): teacher corpus, the variant graph, lookups.
- [../kernel.md](../kernel.md): the generate and detect DAGs, shared canonicalisation.
- [../detection.md](../detection.md): correct-then-match and findings.
- [../orchestration.md](../orchestration.md): collectors and the feedback loop.
