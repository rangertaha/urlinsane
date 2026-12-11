# Supply-chain detection

Supply-chain attack detection is urlinsane-rs's **flagship scenario**. A dependency that looks almost
like a popular one — `reqwests` for `reqwest`, `python-dateuti1` for `python-dateutil`, a homoglyph
swap, a `-js`/`-cli` affix — is the classic typosquat vector. Detection answers one question for every
dependency a project pulls in: *is this a likely imitation of a protected name, and if so, which one,
and how sure are we?*

It is one scenario on a generic engine, not a bespoke tool. The same confusability engine that
*generates* likely variants of a name runs in reverse to *detect* them, and the supply-chain scenario
simply supplies the classes (`Package` first), the data sources (registry metadata), the context
features (ecosystem, co-occurring deps), the policy and the gold set.

![Detection dataflow](diagrams/detect-flow.svg)

## Forward, inverse, and the role of context

The engine works in three directions; detection is the inverse one.

- **Forward** — generate the likely typos of a protected name, to find or pre-register them.
- **Inverse** — given a name, generate what it was probably meant to be (the editor's correction
  direction), and check the corrections against the protected names. **This is detection.**
- **Temporal** — given a name's history of variants, predict the next ones (see
  [temporal.md](temporal.md)).

**Context is what keeps inverse detection honest.** Models judge a string *in context* — its
ecosystem/registry, the target it may imitate, the dependencies it co-occurs with, its semantics, its
language/script — never in isolation. The same name can be innocent in one project and a squat in
another, so a verdict is always relative to a context, not a property of the string alone.

## The `detect` service: correct, then match

`detect` is the core service. It runs the engine's one pipeline (parse → edit → judge) in the
**correction** direction. Per dependency it:

1. **Parses** the name into a name tree ([tokenizer.md](tokenizer.md)): tokens, roles, structure.
2. **Corrects to known.** The class editor beam-searches `P(kind, intended | observed, context)`,
   with the intended name constrained to a **trie of the protected names** of that registry. Each
   hit is `(target, kind, log-prob)`, and only real protected names can come out. The search is
   **scoped per registry**, so a PyPI name is only ever corrected to PyPI targets.
3. **Backstops.** Approximate-nearest-neighbour retrieval over the confusability embedding, plus
   deterministic **exact structural keys** (affix strip, separator skeleton, token bag, numerals to
   digits, label sequence, one-bit neighbour, confusable skeleton, core under any suffix, the
   `(org, pkg)` key), adds any target the beam missed. These are lookups;
   they never generate.
4. **Checks forward.** For each candidate target, the editor in the **typo** direction scores
   `P(dependency | target, kind, context)`. A pair that both directions agree on is strong evidence;
   a pair only one direction likes is weak.
5. **Combines** those scores with the **intent score** and **metadata signals** into a single **risk
   score** carrying **structured evidence**: the target, the kind, the tree diff, the role of the
   part that changed, and the library patterns that match the diff (`pattern match`).

Correction is better at finding the intended name than similarity search alone. A trained
correction model knows how people actually mistype, so `reqeusts` corrects to `requests` even when
another protected name is closer in raw edit distance. Retrieval stays as a backstop, not the
primary step. The algorithm pages describe the correction for each kind
([algorithms/](algorithms/README.md)).

### Intent: accidental vs intentional

Every candidate carries an `intent` score that separates an **accidental** human slip — a fat-finger,
a misspelling, a mis-hearing, which cluster at keyboard/phonetic distance 1 — from an **intentional**
construction: a **homoglyph** swap, a **combosquat**, an **affix** (`-js`, `-cli`), a **semantic**
substitution. Detection rates an intentional-looking variant of a popular target far higher than an
accidental-looking one.

This is the **main lever against false positives**: *an accidental-looking near-duplicate rates lower
than an intentional-looking one at the same edit distance.* Edit distance alone cannot tell a careless
typo of a real package from a crafted lookalike; the intent head can, because it was trained with mined
accidental typo pairs as negatives and adversarial / known-squat pairs as positives.

### Metadata signals

Context from the registry sharpens the score further: a **new package**, a large **download gap**
against the popular target it resembles, the presence of **install scripts**, a recent **maintainer
change** (or a lookalike maintainer). These combine with the model scores rather than overriding them.

### Structured evidence

A finding is never just a number. `detect` emits **structured evidence**: the matched target, the
kind, the **tree diff** (the smallest edit script between the two name trees, naming the part that
changed and its role), the matching patterns from the pattern library, both directions'
log-probs, the intent evidence and the popularity gap. A
build-failing finding can always say *why*:

```
python-dateuti1-cli → python-dateutil   (pypi)
  insert  AFFIX_ROLE "cli"  attaches_to CORE      namespace.affix
  edit    CORE "dateutil": l → 1 at 7             visual.homoglyph
  correct −0.4 · forward −2.1 · intent 0.93 (intentional) · 41k× download gap
```
The `explain` service reads this evidence back out.

### Never flagged

**Exact matches and allowlisted names are never flagged as string variants.** They are dropped before
correction, so they never reach a string score at all. "Exact" means the same registry identity
(the registry's own identity key), never a Unicode, case or zero-width fold: a name that only
matches a protected name after such a fold is not exact, and the fold is evidence. The identity checks below still run on them:
dependency confusion and repojacking target exactly the names a project already trusts.

## Identity-level checks

Some attacks keep the string and change the **entity**: where the name lives, who owns it, which
version is used ([coverage.md](coverage.md#new-levels-identity-and-generative)). Identity checks
run on the dependency's **entity record** (registry, namespace, owner,
version or ref, links, maintainers, created, signals) built from the manifest and the lexicon.

Correct-then-match stays the core. The editor proposes an identity change as an edit of an
`identity_field`, the same way it proposes a leaf or structure edit. Most identity kinds are then
**checks over existence and facts**, so the **judge stage confirms** each proposal against the
lexicon before it scores. An unconfirmed proposal is dropped.

The fact checks do not depend on the editor's beam. The fields are few, so every active identity
kind's **confirm query** (its row's lexicon-fact predicate) also runs deterministically on every
entity record, exact and allowlisted names included; the editor's proposals add ranking and
the lookalike kinds (`identity.maintainer`, `identity.scope`), and a missed proposal can never hide a
confirmed fact such as a dependency-confusion hit.

| Kind | Proposal | Confirmed by (lexicon fact) |
|---|---|---|
| `identity.registry` (dependency confusion) | the name resolves on another registry | the name is internal (private registry or allowlist) and also exists on a public registry the resolver can reach, published by someone else, or appeared there recently |
| `identity.mirror` | the same name on a different host or mirror | the host is not the expected one for this name |
| `identity.scope` | a scope added, dropped or swapped | the scoped and unscoped names both exist, with different owners |
| `identity.owner_rename` (repojacking) | the owner in `owner/name` is not the original | the owner's **rename or deletion history**: the old name was renamed or deleted and later re-registered |
| `identity.ref` | a mutable ref where an immutable one was expected | the **ref history**: the tag moved, or the ref is a branch or `latest`, not a digest or commit |
| `identity.link` (starjacking) | the metadata links to a popular project | the **link fact**: the linked repository belongs to a different package, and does not link back |
| `identity.maintainer` | a lookalike maintainer or publisher | the maintainer handle corrects to a protected maintainer of the target |
| `identity.expired_domain` | the namespace's domain changed hands | the domain behind a `groupId` or a maintainer's email expired and was re-registered |

A confirmed identity finding carries the same structured evidence, with the changed field in place
of the tree diff:

```
acme-utils  (npm)
  identity.registry  internal@registry.acme.local → public@npmjs.org
  also on public, not published by acme · first published 3 days ago · install script
```

Where a registry does not expose the fact a check needs (ownership or ref history), the check
reports `unknown`, not `clean`.

In bundle mode the checks read the bundle's fact snapshot: registry presence comes from the
existence FSTs, and a history fact not in the snapshot reports `unknown`. A pinned bundle's facts
are as old as the bundle, so a public publish after it was built is caught by `watch` in the
daemon, not by the bundle.

## Hallucination check

LLMs invent package names for common tasks, and attackers register them ("slopsquatting"). The
editor's **generative mode**, `P(name | description, ecosystem)`, is trained on names harvested
from many LLMs ([coverage.md](coverage.md#new-channels)). The harvested names, and the editor's
frequent outputs for the same descriptions, are stored per ecosystem as a **hallucination set**, a
lexicon view (the `HALLUCINATED` role) like the protected names, with the hallucination-frequency facts
([lexicon.md](lexicon.md#facts-for-identity-kinds)).

`detect` and `watch` raise a dependency, or a **newly published** package, whose name matches a
frequent hallucination. The finding is stronger when the package is new and has no history, and
when it did not exist when the hallucination was harvested. The evidence names the task
descriptions that produced it and how many models invented it (or that only the editor predicts
it). A match to a long-standing,
legitimate package is not a finding.

## `scan`, `check`, `watch`

**`scan <path>`** parses manifests and lockfiles and runs `detect` over the full dependency tree,
**including transitive dependencies**. It understands:

- `Cargo.lock`
- `package-lock.json`, `pnpm-lock.yaml`, `yarn.lock`
- `requirements*.txt`, `poetry.lock`
- `go.mod` / `go.sum`
- `pom.xml`
- `Gemfile.lock`
- `Dockerfile` `FROM` lines
- `.github/workflows/*.yml` `uses:` references

It is built for CI: it returns **exit codes**, takes **`--fail-on <severity>`** to gate a build on a
severity threshold, and emits **SARIF** output so findings surface in code-scanning dashboards.

**`check <registry:name>`** runs the same `detect` logic against a single name — a quick, interactive
check without a manifest.

**`watch`** follows registry **new-publish feeds** and flags newly published names that are likely
typos of protected targets, catching a squat as it appears rather than when it lands in a lockfile.
It also raises new publishes that match a frequent hallucination, and new public publishes of a
protected internal name.

## Reproducibility and safety

A `--fail-on` gate must be reproducible even though the learning loop keeps changing the models. The
design keeps the two concerns apart.

- **Pinned detection bundles.** Detection can be served from a self-contained, read-only **bundle**
  (trunk, editor, experts, the kind catalogue snapshot, tries with the protected names, the protected names' ANN index and
  exact-key maps for the backstop, FST lexicon snapshots with the facts and hallucination set the
  checks read, the pattern snapshot, thresholds and scenario) with no daemon and no database — ideal for CI and
  air-gapped use. CI pins a bundle version (`urlinsane scan --backend bundle:v3`); output is
  **deterministic per bundle**. The learning loop builds *candidate* bundles; **`promote` publishes a
  new immutable version**. An old version never changes under a pinned build.
- **Policy ≠ model.** Models emit scores. **Thresholds, severities, allowlists and `--fail-on` are
  declarative policy**, per scenario — tuned without retraining and auditable. Changing what counts as a
  blocking finding never requires touching a model.
- **The gold-set gate.** Promotion may never regress a frozen, per-scenario **gold set** of known-bad
  positives and popular-legit-but-similar hard negatives (think `react` / `preact`). A candidate that
  regresses the gold set is not promoted.
- **Private names stay private.** Names from private manifests and internal registries never
  enter a training set, a collected `signal`, a shared lexicon view or another scenario's bundle;
  only the public target and kind of a confirmed finding feed the loop
  ([orchestration.md](orchestration.md#the-closed-loop-both-directions)). They live in the
  scenario-scoped lexicon layer ([lexicon.md](lexicon.md#provenance-and-safety)), and only that
  scenario's own bundle carries them.
- **Shared canonicalisation.** Per-registry Unicode normalisation (IDNA UTS #46 for domains, PEP 503
  for PyPI, …), punycode and registry rules are one audited kernel-level module applied before **both** store and detect, so the names the store indexes
  and the names detection looks up **cannot drift apart**. Canonicalisation never rewrites a name into its confusable skeleton: the original
  characters are kept, and the skeleton is a separate field used for retrieval, never a substitute
  for the name. Folding a
  homoglyph squat into its skeleton would make it an exact match of its target, and it would never
  be flagged.

## See also

- [networks.md](networks.md) — the encoder and editor behind correction, scores and intent.
- [tokenizer.md](tokenizer.md) — the name tree that evidence is expressed in.
- [data.md](data.md) — where the protected names, variant graph and embeddings come from.
- [deployment.md](deployment.md) — the daemon, the `Backend` trait, and the offline bundle mode.
- [temporal.md](temporal.md) — predicting where a flagged name drifts next.
- [coverage.md](coverage.md) — identity and generative kinds, and the coverage matrix.
- [lexicon.md](lexicon.md) — the existence roles and facts the identity checks read.
