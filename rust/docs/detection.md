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
   digits, label sequence, one-bit neighbour), adds any target the beam missed. These are lookups;
   they never generate.
4. **Checks forward.** For each candidate target, the editor in the **typo** direction scores
   `P(dependency | target, kind, context)`. A pair that both directions agree on is strong evidence;
   a pair only one direction likes is weak.
5. **Combines** those scores with the **intent score** and **metadata signals** into a single **risk
   score** carrying **structured evidence**: the target, the kind, the tree diff, and the role of the
   part that changed.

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
changed and its role), both directions' log-probs, the intent evidence and the popularity gap. A
build-failing finding can always say *why*:

```
python-dateuti1-cli → python-dateutil   (pypi)
  insert  AFFIX_ROLE "cli"  attaches_to CORE      namespace.affix
  edit    CORE "dateutil": l → 1 at 7             visual.homoglyph
  correct −0.4 · forward −2.1 · intent 0.93 (intentional) · 41k× download gap
```
The `explain` service reads this evidence back out.

### Never flagged

**Exact matches and allowlisted names are never flagged.** They are dropped before correction, so they
never reach a score at all.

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

## Reproducibility and safety

A `--fail-on` gate must be reproducible even though the learning loop keeps changing the models. The
design keeps the two concerns apart.

- **Pinned detection bundles.** Detection can be served from a self-contained, read-only **bundle**
  (trunk, editor, experts, tries with the protected names, FST lexicon snapshots, thresholds and
  scenario) with no daemon and no database — ideal for CI and
  air-gapped use. CI pins a bundle version (`urlinsane scan --backend bundle:v3`); output is
  **deterministic per bundle**. The learning loop builds *candidate* bundles; **`promote` publishes a
  new immutable version**. An old version never changes under a pinned build.
- **Policy ≠ model.** Models emit scores. **Thresholds, severities, allowlists and `--fail-on` are
  declarative policy**, per scenario — tuned without retraining and auditable. Changing what counts as a
  blocking finding never requires touching a model.
- **The gold-set gate.** Promotion may never regress a frozen, per-scenario **gold set** of known-bad
  positives and popular-legit-but-similar hard negatives (think `react` / `preact`). A candidate that
  regresses the gold set is not promoted.
- **Shared canonicalisation.** Unicode/homoglyph normalisation, punycode and registry rules are one
  audited kernel-level module applied before **both** store and detect, so the names the store indexes
  and the names detection looks up **cannot drift apart**. Canonicalisation never rewrites a name into its confusable skeleton: the original
  characters are kept, and the skeleton is stored as a separate field used for retrieval. Folding a
  homoglyph squat into its skeleton would make it an exact match of its target, and it would never
  be flagged.

## See also

- [networks.md](networks.md) — the encoder and editor behind correction, scores and intent.
- [tokenizer.md](tokenizer.md) — the name tree that evidence is expressed in.
- [data.md](data.md) — where the protected names, variant graph and embeddings come from.
- [deployment.md](deployment.md) — the daemon, the `Backend` trait, and the offline bundle mode.
- [temporal.md](temporal.md) — predicting where a flagged name drifts next.
