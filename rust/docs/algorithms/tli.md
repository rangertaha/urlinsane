# tli — TLD Insertion

## Summary

- **Family:** Domain structure.
- **Mode:** Constrained.
- **Rust kind:** `domain.level_squat`.
- **Intent prior:** intentional.
- **Classes:** `Domain` only.
- **Networks:** the `Domain` trunk's parse heads build the name tree; the `Domain` **editor** grafts
  the whole tree under a new suffix at the structure level and decodes the suffix through the trie
  `models/class/Domain/vocab/domain.level_squat` (the PSL ICANN suffixes). Both directions.

## What it captures

Levelsquatting: the whole target, suffix included, becomes the leading labels of a name under
another suffix. `example.com` → `example.com.br`, `example.com.nl`, `paypal.com.co`. Nothing is
misspelled or substituted, so there is no character edit to catch. The name the reader checks for is
present in full, and it defeats the check most people make: "does the address contain the name I
expect". A truncating address bar, common on phones, shows the leftmost part first.

It differs from [si](si.md), where a label goes in front of a name the target still owns. Here the
target owns nothing. The PSL parse of the result splits the shape in two:

- `example.com.br`: `com.br` is itself a public suffix, so this is a direct registration of
  `example` under `com.br`. One registration per target.
- `example.com.nl`: `com.nl` is not a suffix, so the registrable name is `com.nl` and `example` is a
  subdomain of it. Whoever holds `com.nl` can mint `paypal.com.nl`, `bank.com.nl` and every other
  target at no extra cost.

The Go teacher (`internal/plugins/variant/tli`) appends every suffix of the compiled-in PSL (ICANN
and private sections, wildcards dropped) to the whole name, skipping its own (`example.com.com` is a
repetition). Rows whose appended suffix is in the private section (`com.de`, `com.ru`, `github.io`)
are [fsd](fsd.md)'s and are relabelled `domain.delegated`.

## Walkthrough

**Go test case.** From `internal/plugins/variant/tli/tli_test.go`:

```go
// a second suffix appended after the real one.
func TestGeneratesKnownVariants(t *testing.T) {
	got := tli.Spec([]string{"com", "net", "co.uk"}).Gen("example.com")
	want := []string{"example.com.net", "example.com.co.uk"}
```

A subset check (`varianttest.Missing`); with this inline list (no fixture) Go skips `com` (the
name's own suffix) and emits exactly these two. The other tests are rules Rust keeps: never the
input, no duplicates, nothing for an empty name.

**Parse.** The test input, and a realistic squat after grafting:

```
example.com                     paypal.com.nl
HOST                            HOST
└─ REGISTRABLE                  ├─ SUBDOMAIN-PHRASE  (the target's whole tree)
   ├─ LABEL                     │  ├─ CORE  paypal
   │  └─ CORE  example          │  └─ SUFFIX-shaped label  com
   └─ SUFFIX                    └─ REGISTRABLE  com.nl   (held by the squatter)
      └─ TLD  com
```

**Typo direction.** The structure level grafts the target's tree under a new `SUFFIX`; the leaf level
decodes that suffix through the ICANN trie. With the test list the trie holds `net` and `co.uk`, so
the Go `want` outputs are the only outputs and both are training targets. For `paypal.com`
(illustrative log-probs):

```
paypal.com.br   −1.2   direct: com.br is a real suffix
paypal.com.co   −1.5   direct
paypal.com.nl   −1.9   hosted under com.nl, a plain registration
paypal.com.it   −2.4   hosted: reads like a second level, is not one
paypal.com.tk   −4.0   (teacher: same weight as .br)
```

**Correction direction.** `example.com.net` → `<domain.level_squat> example.com`: the structure level
lifts the target's tree back out. For the squat, `paypal.com.nl` → `<domain.level_squat> paypal.com`
through the protected-name trie. For `paypal.com.br` it also emits `<domain.suffix_swap>` with its own
probability (see [tld](tld.md)).

**Detect** (illustrative):

```
candidate   paypal.com.nl
target      paypal.com            kind domain.level_squat
tree diff   graft REGISTRABLE "paypal.com" under REGISTRABLE "com.nl"
log-probs   correct −0.2   forward −1.9
intent      0.95 (host com.nl already serves 14 other protected targets)
```

## The network

**Parse.** In the [name tree](../tokenizer.md#the-name-tree) this kind **re-roots the host**: the
target's whole tree becomes a subtree under someone else's `REGISTRABLE` (`com.nl`) or under a new
`SUFFIX` (`com.br`). Re-parsing the result with the PSL (D) records which.

**Structure level.** The `Domain` editor proposes the **graft** and learns where it is common: under
`com.br`, `com.au`, `com.co`, where `<target-suffix>.<cc>` reads as a real second level. In the
correction direction it undoes the graft.

**Leaf level.** Typo direction, `P(variant | name, domain.level_squat, context)`: the editor copies
the whole target and decodes the appended suffix through the ICANN trie. Correction direction: kind
token first, then the intended name through the protected-name trie.

**Vocabulary.** The PSL ICANN section, shared with tld, frozen into the bundle. `exhaustive` walks
every suffix with network scores.
The trie is a query over the [lexicon](../lexicon.md) (`SUFFIX where fact.section = 'icann'`), and its
result hash is frozen into the bundle. Each generated variant is also checked against the lexicon's
existence roles (`DOMAIN`) and marked `registered` or `unregistered`; a correction to a name that
does not exist is discarded.

**Context.** Target embedding, language and script (the audience's country). **Suffix and host facts**
are lexicon facts joined into `Context` per trie entry: registrable-at (direct, or a subdomain of a
host),
whether the host is registered and how many targets it already hosts (CT logs, later L5), whether
`<target-suffix>.<new-suffix>` reads naturally, suffix popularity and abuse rate.

## Lexicon

What this kind reads from and adds to the [lexicon](../lexicon.md), always through the class's
view ([scoped by class](../lexicon.md#scoped-by-class)):

- **Gazetteer roles read:** `SUFFIX` and the target's full `DOMAIN`.
- **Slot:** Constrained: `SUFFIX where fact.section = 'icann'` for the appended suffix.
- **Existence check:** against the class's existence role ([existence by class](../lexicon.md#existence-by-class)); a correction to a name that does not exist is discarded.
- **Facts used:** Cost and abuse rate of the appended suffix.
- **Adds back:** Registered level-squats as `DOMAIN` entries.

## Training data

- **L0 teacher.** `rust/corpus/tli/_any/domain.jsonl`. Typo, correction (flipped) and structure
  pairs. Uniform, low weight.
- **Whole-host rows.** `--whole-host` rows (`"scope": "host"`) graft hosts that carry a subdomain
  (`www.example.com.nl`).
- **Real positives** (`source = real`): hosts in CT logs and phishing feeds whose leftmost labels are
  a protected registrable name followed by another suffix. Level-squat hosts are clustered (one host,
  many targets), so positives are weighted per host.
- **Negatives.** Legitimate country sites owned by the target (`example.com.br` held by Example's
  Brazilian subsidiary), found by registrant or redirect.
- **Feedback.** L5 lookups; level-squat host registrations are worth collecting proactively.
- **Splits.** By target and by time; also by host, so one host's targets do not span splits.

## In the DAG

Generate: canonicalise (**D**) → PSL split (**D**) → parse heads (**NN**) → editor, structure level:
graft under a new suffix (**NN**) → join suffix and host facts (**D**) → editor, leaf level, suffix
through the ICANN trie (**NN**) → reassemble, PSL re-parse, dedupe (**D**) → intent head (**NN**) →
emit (**D**).

Detect: canonicalise (**D**) → split into labels (**D**) → parse heads (**NN**) → editor correction
beam over the protected-name trie (**NN**) → backstop: ANN retrieval (**NN**) and label sequence
(**D**) → editor forward check (**NN**) → tree diff, host facts, ownership and lookup join (**D**) →
intent head (**NN**) → merge, score, apply-policy, emit (**D**).

## Detection

The correction beam returns `(target, kind, log-prob)`. A whole-string embedding sees
`paypal.com.nl` as a long string with a foreign tail and understates the match, so the backstop's
**label sequence** key matters: any leading run of labels equal to a protected registrable name,
followed by at least one more label. A lookalike in the leading labels (`paypa1.com.nl`) adds the
character kind token.

Evidence: target, appended suffix, registrable-at (direct or hosted), the host and how many other
protected targets it hosts, the tree diff, correction and forward log-probs and, after L5,
resolution, host registrant and certificate. The evidence cites the matching [pattern](../networks.md#the-core-types) when one exists (`.com → .com.br`, structure level).

## Evaluation

- **Typo hit-rate@N** (N = 20, 100) of real level-squat hosts, on the time and host split.
- **Correction top-1** with kind `domain.level_squat`, and confusion against `domain.suffix_swap` and
  `domain.delegated`.
- **Oracle coverage:** the top N covers the suffixes of known level-squat hosts; `exhaustive` equals
  the teacher's ICANN-suffix rows for the same PSL version (a test).
- **Teacher rules as tests:** never the input, never the name's own suffix, no duplicates.
- **Host clustering:** share of known level-squat hosts in the top N for every target they imitate.
- Gold-set cases: `paypal.com.nl` (hosted), `paypal.com.co` (direct), `paypa1.com.nl` (with
  homoglyph); negative: a target-owned `example.com.br`.

## Limits and open questions

- The two shapes may deserve two kinds: direct registration and hosted subdomain carry different
  costs and remediations (registrar complaint versus host takedown).
- `tli` and `tld` share outputs wherever `<suffix>.<cc>` is a PSL entry; correction emits both kind
  tokens, but should generate keep one? (README open question.)
- Appending private-section suffixes is [fsd](fsd.md); the boundary is the PSL section. Some
  `com.<cc>` names that read like level-squat hosts (`com.de`, `com.ru`) are private-section
  suffixes, so they fall on the fsd side.
- The name tree for a hosted graft needs an agreed node name for the target's subtree; the parse
  above is a sketch until [../tokenizer.md](../tokenizer.md) fixes it.

## See also

- [README.md](README.md): the two directions, decoding modes and families.
- [tld](tld.md), [sld](sld.md), [si](si.md), [fsd](fsd.md): the other domain structure kinds.
- [../tokenizer.md](../tokenizer.md): the name tree, grafting, structure permutations.
- [../lexicon.md](../lexicon.md): the tag database the tries and facts are queries over.
- [../networks.md](../networks.md): the trunk and its heads, the editor, trie decoding.
- [../data.md](../data.md): teacher corpus, whole-host mode, lookups.
- [../kernel.md](../kernel.md): the generate and detect DAGs.
- [../detection.md](../detection.md): correct-then-match and findings.
