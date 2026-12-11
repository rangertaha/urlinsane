# sld — Wrong Second-Level Domain

## Summary

- **Family:** Domain structure.
- **Mode:** Constrained.
- **Rust kind:** `domain.sld_swap`.
- **Intent prior:** intentional.
- **Classes:** `Domain` only, and only names whose public suffix has two labels.
- **Networks:** the `Domain` trunk's parse heads build the name tree (`SLD` from the PSL split); the
  `Domain` **editor** substitutes the `SLD` at the structure level and decodes it through the trie
  `models/class/Domain/vocab/domain.sld_swap` (second-level labels of the PSL ICANN section, grouped
  by ccTLD). Both directions.

## What it captures

Under a ccTLD that delegates a second level, the registrable name sits one label deeper:
`bbc.co.uk`, not `bbc.uk`. Those second-level labels are a small, semantically loaded set: `co`,
`org`, `me`, `ltd`, `net`, `ac`, `gov`, `nhs`, `sch` under `uk`; `com`, `net`, `org`, `edu`, `gov`,
`asn`, `id` under `au`; `co`, `ne`, `or`, `ac`, `go` under `jp`. The kind swaps one for a sibling
under the **same** ccTLD: `bbc.co.uk` → `bbc.org.uk`, `bbc.me.uk`; `nab.com.au` → `nab.net.au`;
`ox.ac.uk` → `ox.co.uk`, `ox.org.uk`.

It keeps the country and changes the category. A reader checking "is this the UK site?" sees
`.uk` and the brand and stops there. [tld](tld.md) replaces the whole suffix, so `example.co.uk`
becomes `example.com` or `example.de`, a different country.

The Go teacher (`internal/plugins/variant/sld`) indexes the two-label PSL entries by their final
label and swaps in every sibling. Its list is the compiled-in PSL with both sections, so siblings
include private two-label entries (`barsy.uk`, `0am.jp`); the Rust trie is ICANN only, and those
teacher rows are relabelled `domain.delegated` ([fsd](fsd.md)) or dropped. Names with a one-label suffix produce nothing; inventing a
second level for `example.com` is [tli](tli.md)'s job. A domain that keeps its exact string but is
re-registered after expiry is `identity.expired_domain`
([coverage.md](../coverage.md#new-levels-identity-and-generative)), not `sld`.

## Walkthrough

**Go test case.** From `internal/plugins/variant/sld/sld_test.go`:

```go
// the second-level label swapped for a sibling under the same TLD.
func TestGeneratesKnownVariants(t *testing.T) {
	got := sld.Spec([]string{"co.uk", "org.uk", "ac.uk"}).Gen("example.co.uk")
	want := []string{"example.org.uk", "example.ac.uk"}
```

A subset check (`varianttest.Missing`); with this inline list (no fixture) Go emits exactly these
two. The other tests are rules Rust keeps: never the input, no duplicates, nothing for an empty name.
Go also returns nothing for `example.com` (no second level to swap), though no test asserts it.

**Parse.** The test input and a realistic target:

```
example.co.uk                   ox.ac.uk
HOST                            HOST
└─ REGISTRABLE                  └─ REGISTRABLE
   ├─ LABEL                        ├─ LABEL
   │  └─ CORE  example             │  └─ CORE  ox
   └─ SUFFIX                       └─ SUFFIX
      ├─ SLD  co                      ├─ SLD  ac
      └─ TLD  uk                      └─ TLD  uk
```

**Typo direction.** The structure level substitutes `SLD` with a same-role token; the leaf level
decodes it through the trie of `uk` siblings. With the test list that trie is `org` and `ac`, so the
Go `want` outputs are the only outputs and both are training targets. For `ox.ac.uk`
(illustrative log-probs):

```
ox.co.uk    −0.7   academic → commercial, open and cheap
ox.org.uk   −1.2
ox.me.uk    −2.5
ox.gov.uk   −8.9   restricted (teacher: same weight as co)
```

**Correction direction.** `example.ac.uk` → `<domain.sld_swap> example.co.uk`: core and TLD copied,
the `SLD` decoded through the protected-name trie. For the squat, `ox.co.uk` →
`<domain.sld_swap> ox.ac.uk`.

**Detect** (illustrative):

```
candidate   ox.co.uk
target      ox.ac.uk              kind domain.sld_swap
tree diff   replace SLD "ac" → "co" under TLD "uk"
log-probs   correct −0.3   forward −0.7
intent      0.85 (target is academic; candidate category is open to anyone)
```

## The network

**Parse.** The PSL split tags `co` in `bbc.co.uk` as `SLD` and `uk` as `TLD` inside the `SUFFIX`
phrase; the parse heads respect it. In the [name tree](../tokenizer.md#the-name-tree) this kind
replaces the `SLD` subtree, keeping the TLD.

**Structure level.** The `Domain` editor proposes a **same-role substitution** of `SLD`, and only
when an `SLD` exists. In the correction direction it marks the `SLD` to restore.

**Leaf level.** Typo direction, `P(variant | name, domain.sld_swap, context)`: the editor copies core
and TLD and decodes the `SLD` through that ccTLD's sibling trie (a handful to a few dozen). What it
learns is **category semantics**: the transition matrix per ccTLD (`ac.uk` → `co.uk` likely; `co.uk`
→ `gov.uk` unlikely, since `gov` needs proof of status). Correction direction: kind token first,
then the intended name through the protected-name trie.

**Vocabulary.** The two-label ICANN entries grouped by ccTLD, rebuilt per PSL version and frozen into
the bundle. Sibling sets are small, so `exhaustive` is cheap.
The trie is a query over the [lexicon](../lexicon.md) (`SLD` entries `->part_of->` the ccTLD `<cc>`, the relation that puts `co.uk` under `uk`), and its result hash
is frozen into the bundle. Each generated variant is also checked against the lexicon's existence
roles (`DOMAIN`) and marked `registered` or `unregistered`; a correction to a name that does not
exist is discarded.

**Context.** Target embedding (a university, a charity, a company); language and script weakly,
since the target fixes the country. **Second-level facts** are lexicon facts joined into `Context`
per trie
entry: category (commercial, academic, government, personal), eligibility (open `co`, `org`, `me`,
`net` versus restricted `gov`, `ac`, `nhs`, `police`, `edu.au`), cost, popularity, abuse rate.

## Lexicon

What this kind reads from and adds to the [lexicon](../lexicon.md), always through the class's
view ([scoped by class](../lexicon.md#scoped-by-class)):

- **Gazetteer roles read:** `SLD`, `SUFFIX` and `CORE`.
- **Slot:** Constrained: `SLD` entries under the same ccTLD (`co`, `org`, `ac`, `gov`, `net` under `uk`).
- **Existence check:** against the class's existence role ([existence by class](../lexicon.md#existence-by-class)); a correction to a name that does not exist is discarded.
- **Facts used:** Whether each `SLD` is open to registration (`gov` and `ac` usually are not).
- **Adds back:** Registered swaps as `DOMAIN` entries.

## Training data

- **L0 teacher.** `rust/corpus/sld/_any/domain.jsonl`. Typo, correction (flipped) and structure
  pairs. Uniform over siblings, low weight.
- **Real positives** (`source = real`): lookalikes under sibling second levels from CT logs and
  phishing feeds. Scarcer than for tld; category embeddings share strength across ccTLDs.
- **Negatives.** One organisation holding several siblings, and unrelated organisations that share a
  label across categories (`abc.co.uk` and `abc.org.uk` owned by different, legitimate parties).
- **Feedback.** L5 lookups via the lookup collector, as in [tld](tld.md).
- **Splits.** By target and by time.

## In the DAG

Generate: canonicalise (**D**) → PSL split, guard (suffix has two labels) (**D**) → parse heads
(**NN**) → editor, structure level: substitute `SLD` (**NN**) → join second-level facts (**D**) →
editor, leaf level, `SLD` through the sibling trie (**NN**) → reassemble, dedupe (**D**) → intent
head (**NN**) → emit (**D**).

Detect: canonicalise (**D**) → PSL split (**D**) → parse heads (**NN**) → editor correction beam over
the protected-name trie (**NN**) → backstop: ANN retrieval (**NN**) and core under any suffix,
filtered to the same ccTLD (**D**) → editor forward check (**NN**) → tree diff, ownership and lookup
join (**D**) → intent head (**NN**) → merge, score, apply-policy, emit (**D**).

## Detection

The correction beam returns `(target, kind, log-prob)`. The backstop's **core under any suffix** key
finds protected names with the same core; keeping those with the same ccTLD and a different second
label isolates this kind. A candidate under the bare ccTLD (`bbc.uk` for `bbc.co.uk`) is a
[tld](tld.md) swap. The forward check scores the pair in the typo direction.

Evidence: target, both second-level labels and their categories, eligibility, the tree diff,
correction and forward log-probs and, after L5, registrant match and resolution. A match into a
restricted category raises a separate flag: it should not be registrable, so it suggests a lookalike
hosted elsewhere or a compromise. The evidence cites the matching [pattern](../networks.md#the-core-types) when one exists (`co.uk → org.uk`, structure level).

## Evaluation

- **Typo hit-rate@k** (k = 3, 10) of real sibling lookalikes; counts, since the set is small.
- **Correction top-1** with kind `domain.sld_swap`, and confusion against `domain.suffix_swap`.
- **Oracle coverage:** `exhaustive` equals the teacher's ICANN sibling set for the same PSL version
  (a test); the top k covers the siblings of known lookalikes.
- **Teacher rules as tests:** never the input, no duplicates, nothing for a one-label suffix.
- **Transition calibration** per ccTLD.
- Gold-set cases: `bbc.org.uk` for `bbc.co.uk`, `ox.co.uk` for `ox.ac.uk`, `nab.net.au` for
  `nab.com.au`; negatives where one organisation holds both siblings.

## Limits and open questions

- Category semantics are not in the PSL. The category for each second level must be curated data;
  who maintains it?
- Some ccTLDs have dozens of geographic second levels (`.jp` prefectures, `.br` cities) that are not
  categories at all. Treat them as one "geographic" category?

## See also

- [README.md](README.md): the two directions, decoding modes and families.
- [tld](tld.md), [si](si.md), [tli](tli.md), [fsd](fsd.md): the other domain structure kinds.
- [../tokenizer.md](../tokenizer.md): `SLD` and `SUFFIX` roles, the name tree, permutations.
- [../lexicon.md](../lexicon.md): the tag database the tries and facts are queries over.
- [../networks.md](../networks.md): the trunk and its heads, the editor, trie decoding.
- [../data.md](../data.md): teacher corpus, the variant graph, lookups.
- [../kernel.md](../kernel.md): the generate and detect DAGs.
- [../detection.md](../detection.md): correct-then-match and findings.
