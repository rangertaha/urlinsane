# Coverage: far beyond the Go teacher

The Go version covers one slice of the problem: single-string edits of a few kinds of name. The Rust
engine is built to cover much more without code changes. Classes, kinds, channels and teachers are
all **data**, and one architecture (parse → edit → judge, encoder and editor) runs them all.

![Coverage axes](diagrams/coverage.svg)

## What the Go version covers

| Axis | Go today |
|---|---|
| **Classes** | 5: domain, email, package (npm, PyPI; small samples for crates and RubyGems), repository (GitHub, GitLab), username |
| **Kinds** | 32 algorithms, all edits of one string: characters, separators, tokens, labels, suffixes |
| **Channels** | keyboard (203 layouts with 8 modifier states each, deduplicated to about 30 distinct adjacency sets for neighbour slips; no layer slips), spelling and sound lists per language, numeral words, separator and token-order edits (structure slip), homoglyph tables, bit flips, and a fixed affix, combo and suffix vocabulary (adversarial): 8 of the 17 channels |
| **Levels** | the string only; no edits of registry, owner, version or metadata |
| **Checks** | DNS, WHOIS, geo, IDN, PTR, package, repository and user lookups; one dependency-confusion analysis |
| **Sources** | its own rules and the `datasets/` lists |

That is the **teacher's** coverage. The Rust plan treats it as the seed, not the boundary.

## The coverage model

A variant is described on five axes. The Go version occupies a small corner of each.

1. **Class**: what is named (a PyPI package, a VS Code extension, an S3 bucket, a Hugging Face
   model, a person).
2. **Channel**: how the variant comes about (a keyboard slip, a touch-screen slip, mis-hearing,
   mis-reading, a half-remembered name, transliteration, a machine error, an LLM's invention, a
   deliberate attack).
3. **Level**: what changes. A **leaf** (characters in a token), the **structure** (tokens and tags),
   the **identity** (registry, namespace, owner, version, links), or nothing at all: a
   **generative** kind invents a name from a description, with no source name.
4. **Resource**: what the channel depends on: a keyboard layout, a language, a script, a font set,
   a speech model.
5. **Intent**: accidental, machine, or intentional.

A **kind** is a point on these axes, declared as a row of data. The Go version's 32 algorithms are
34 rows (see [algorithms/](algorithms/README.md)). Everything below adds rows, classes, channels and
teachers, not code.

## The kind catalogue

Kinds live in a `kind` table, versioned like the lexicon:

```
kind { id, channel, level, op, roles_read, roles_written, intent_prior,
       expert?, constraint_query?, identity_field?, confirm_query?, classes, teachers, status }
```

- **`expert`** names the lexical expert a leaf edit routes to (`keyboard`, `voice`, `ocr`, …).
- **`constraint_query`** is the lexicon query that builds the kind's trie, if it is constrained.
- **`identity_field`** names the entity attribute an identity-level kind changes, and
  **`confirm_query`** the lexicon-fact predicate that confirms it.
- **`status`** is `experimental`, `active` or `retired`. A new kind starts experimental, trained at
  low weight, until evaluation and `promote` make it active.

A full row, for the seed kind `keyboard.substitute` ([acs](algorithms/acs.md)):

```
kind { id: keyboard.substitute, channel: keyboard, level: leaf, op: substitute,
       roles_read: [CORE, WORD], roles_written: [],
       intent_prior: accidental, expert: keyboard, constraint_query: —,
       identity_field: —, confirm_query: —,
       classes: [all text classes: Domain, Package@*, Username, …],
       teachers: [go:acs, observed], status: active }
```

The "All kinds" table in [algorithms/](algorithms/README.md#all-kinds) is an excerpt of the 34 seed
rows, with some fields only. New rows are added the same way: for example, the keyboard channel
adds `keyboard.layer_miss`, `keyboard.dead_key` and `keyboard.layout_confusion` as experimental
rows ([keyboard.md](keyboard.md#kinds)), and, for the `Shortcut` class, `keyboard.chord_modifier`,
`keyboard.chord_neighbour`, `keyboard.chord_os_swap` and `keyboard.chord_layout_remap`
([keyboard.md](keyboard.md#shortcuts-chord-typos-and-suggestions)).

The editor's kind vocabulary is the set of experimental and active rows, so an experimental kind
can be trained; only active kinds are sampled on the request path and counted by policy. Adding a
kind adds a token, and its weights are learned at the next training run. A retired kind keeps its
token id, so ids stay stable across bundles. No operator or service changes.

## New channels

Each channel is either an **expert** (one shared model per channel, conditioned on its resource,
with a per-resource adapter only where its coverage cells show the shared model is weak;
[decisions](decisions.md) #30) or a **simulator** that produces training pairs offline. Simulators teach
experts; they are never on the request path.

| Channel | Expert at runtime | Teacher / simulator offline | Example |
|---|---|---|---|
| keyboard (physical typing) | `keyboard/<layout>`: one shared model over the ~200 layouts' `(key, layer)` tables, weighted by priors from known typos ([keyboard.md](keyboard.md)); also the channel of [co](algorithms/co.md), [cr](algorithms/cr.md), [cs](algorithms/cs.md), which run on the class editor | Go teacher; observed typos; consented keystroke data | `reqeusts`, npm `string_decoder` → `string-decoder` (missed Shift); chords: `Cmd+W` → `Cmd+Q` |
| **touch** | `touch/<layout>` | touch-target model of mobile keyboards; autocorrect replay | `lodasj` |
| **swipe and autocorrect** | `touch/<layout>` | swipe-path simulator; dictionary autocorrect | `lodash` → `lavish` |
| spelling | `misspelling/<lang>` | Go teacher; mined corrections | `seperate` |
| sound | `phonetic/<lang>` | Go teacher; pronunciation dictionaries | `yutup` |
| **numeral** | `numeral/<lang>`, constrained to numeral words ([cns](algorithms/cns.md), [ons](algorithms/ons.md)) | Go teacher; CLDR and Wiktionary numeral lists | `4chan` ↔ `fourchan`, `first-bank` ↔ `1st-bank` |
| **structure slip** | class editor, structure level: separators, dots and token order ([di](algorithms/di.md), [do](algorithms/do.md), [dhs](algorithms/dhs.md), [hi](algorithms/hi.md), [ho](algorithms/ho.md), [sep](algorithms/sep.md), [tos](algorithms/tos.md)); accidental or intentional per kind | Go teacher; observed install errors | `wwwexample.com`, `dateutil-python` |
| **voice / dictation** | `voice/<lang>` | text-to-speech → speech-to-text round trips | `pytorch` → `pietorch`, `pie-torch`; `numpy` → `numbpie` |
| **reading / OCR** | `ocr/<script>` | render under many fonts → OCR round trips; screenshots | `rn` ↔ `m`, `cl` ↔ `d` |
| visual (homoglyph) | `visual/<script>` | Unicode `confusables.txt` (UTS #39); glyph rendering | `pаypal` (Cyrillic `а`) |
| **transliteration** | `translit/<from>-<to>` | ICU and national romanisation tables | `яндекс` ↔ `yandex`, `jingdong` |
| **semantic** | `semantic/<lang>` | synonyms, antonyms, translations, abbreviations | `fast-json` ↔ `quick-json`, `config` ↔ `cfg` |
| **recall (memory)** | class editor, structure level | real install logs and issue reports | `beautifulsoup` ↔ `beautiful-soup4` |
| **encoding and Unicode** | class editor, leaf level, constrained | NFC/NFKC folds, case folds, zero-width and bidi characters, mojibake | `paypal` with U+200B in a display name |
| machine (bit flip) | class editor, constrained | Go teacher | `goofle` |
| **LLM hallucination** | editor, generative mode | prompting many LLMs for packages and harvesting names that do not exist | `flask-jwt-simple-auth` |
| adversarial | class editor, structure and identity levels | known squats, advisories, threat reports | `python3-dateutil` |

The **encoding and Unicode** channel only yields a distinct name where the class's registry keeps
the characters. Where the registry folds them, the result is the target's own identity: IDNA
(UTS #46) mapping removes U+200B and applies NFKC and case folding to domain labels, PyPI and
crates.io fold case and separators, and most package registries accept only ASCII. There the
identity filter drops the variant, and the channel matters on the detect input side instead: a
name that needed folding, or that carries bidi controls, is evidence of obfuscation even when it
folds to an allowed name. Canonicalisation applies each registry's own folding, not a global NFKC,
because NFKC would merge names that a platform keeping raw Unicode treats as distinct.

The **LLM hallucination** channel ("slopsquatting") is new in kind, not just in degree. Its source is
a task description ("parse JWT in Flask"), not a name. The editor runs in **generative mode**:
`P(name | description, ecosystem)`, trained on names LLMs invented. The harvested names, with how
many models invented each, are the `HALLUCINATED` lexicon entries ([lexicon.md](lexicon.md)); the
generative mode extends them to task descriptions nobody harvested. `generate` lists the likely
hallucinations so they can be pre-registered or blocked, and `detect` raises a newly published
package that matches a frequent hallucination.

Harvesting sends only synthetic task descriptions to the LLMs, never customer prompts, manifests or
protected names, and keeps each provider's terms on the teacher's licence record. Model output is
data: a harvested name enters only after it passes the class's split grammar and charset. A list
of unregistered hallucinations is also a target list for attackers, so generative listing is a
capability of the scenario, and its unregistered results go only to that scenario's users.

## New levels: identity and generative

The Go version only edits the string. Many real supply-chain attacks keep the string and change
the **entity**: where it lives, who owns it, which version is used. The name tree becomes the core of
an **entity record**:

```
Entity { tree: NameTree, class, registry, namespace, owner, version_or_ref,
         links (repository, homepage), maintainers, created, signals }
```

**Identity-level kinds** edit those fields:

| Kind | What changes | Example |
|---|---|---|
| `identity.registry` (dependency confusion) | same name, different registry | internal `acme-utils` published on public npm |
| `identity.mirror` | same name, different host or mirror | `docker.io/library/nginx` ↔ `ghcr.io/…/nginx` |
| `identity.owner_rename` (repojacking) | a renamed or deleted owner's old name is re-registered | `github.com/oldorg/tool` |
| `identity.scope` | scope added, dropped or swapped (string kept; [nsc](algorithms/nsc.md) changes the string) | `@acme/tool` and `acme-tool` both exist, with different owners |
| `identity.ref` | a mutable ref where an immutable one was expected | `actions/checkout@v4` ↔ a moved tag; `image:latest` |
| `identity.link` (starjacking) | metadata points at a popular project it isn't | a package whose repository URL is `github.com/psf/requests` |
| `identity.maintainer` | a lookalike maintainer or publisher | `pypa-bot` publishing as `pypa` |
| `identity.expired_domain` | the domain behind a namespace expires and is re-registered | a Maven `groupId` domain; a maintainer's email domain |

Detection for these reads the entity record and the lexicon's facts. Most are **checks over
existence and facts**, so the editor proposes the identity change and the judge stage confirms it
against the lexicon. On `detect`, every active identity kind's `confirm_query` also runs directly
on every dependency's entity record, including exact and allowlisted names, so a proposal the
editor missed never skips a check. Where a fact is missing, the check reports `unknown`
([detection.md](detection.md#identity-level-checks)).

**Generative kinds** have no source name: LLM hallucination, and brand-new names built from a
protected brand's vocabulary (a "brand-adjacent" name such as `paypal-checkout-sdk`).

## New classes

A class is data: a split grammar, a role list, a lexicon view, an existence source, and seed names
([tokenizer.md](tokenizer.md#extending-the-tokenizer-with-data-and-human-input)). The plan covers:

| Area | Classes |
|---|---|
| **Language packages** | npm, PyPI, crates.io, RubyGems, Go modules, Maven Central, NuGet, Packagist, Hex, Pub, CocoaPods, Swift PM, Conda and conda-forge, CRAN, Bioconductor, Julia, LuaRocks, Conan and vcpkg, Homebrew, Debian/RPM package names |
| **Containers and infrastructure** | Docker Hub, GHCR, Quay, ECR Public images; Helm charts (Artifact Hub); Terraform modules and providers; Ansible Galaxy; Puppet Forge; Kubernetes operators |
| **Source forges** | `Repository` on GitHub, GitLab, Bitbucket, Codeberg |
| **CI and automation** | GitHub Actions, GitLab CI components, CircleCI orbs, Azure Pipelines tasks, pre-commit hooks |
| **Extensions** | VS Code Marketplace, Open VSX, JetBrains, Chrome Web Store, Firefox add-ons |
| **AI supply chain** | Hugging Face models, datasets and Spaces; Ollama models; MCP servers and registries; agent plugins and skills |
| **Cloud and hosting** | S3, GCS and Azure bucket names; cloud-hosted subdomains (`*.azurewebsites.net`, `*.herokuapp.com`); CDN hostnames |
| **Identity** | usernames per platform, emails, organisation names, display names, maintainer handles, person names, brand names |
| **Web** | domains, hosts, URLs, IDNs, app-store app names and bundle IDs, ENS names |
| **Input and shortcuts** | keyboard shortcuts per program and OS (`Shortcut@<program>/<os>`, [keyboard.md](keyboard.md#shortcuts-chord-typos-and-suggestions)) |

Class identifiers follow one pattern, `Class@<registry or platform>` where it applies: `Package@npm`,
`ContainerImage@ghcr`, `CiAction@github`, `Module@terraform`, `Chart@artifacthub`,
`Extension@vscode`, `Model@huggingface`, `Dataset@huggingface`, `McpServer@<registry>`,
`Bucket@s3`, `Username@github`, `Shortcut@vscode/macos`, plus `Domain`, `Email`, `Repository`,
`ProfileName`, `PersonName`, `Id` and the fallback class `Unclassed`.

The supply-chain scenario stays the flagship. The other classes are scenarios on the same engine
([scenarios.md](scenarios.md)).

## More teachers

The Go teacher is one of many sources of `(source, variant, kind)` pairs. Each teacher is a
collector with its own manifest and licence record ([orchestration.md](orchestration.md)).

| Teacher | Gives | Notes |
|---|---|---|
| **Go teacher** | the 32 algorithms over `datasets/` | the seed |
| **Other open tools** | their algorithms' outputs (for example dnstwist, URLCrazy, ail-typo-squatting) | only where the licence allows; never copied as code |
| **Channel simulators** | touch, swipe, voice, OCR, transliteration, Unicode folds | synthetic, labelled by construction |
| **Observed human typos** | mined corrections, install-error logs, search reformulations | public sources only |
| **Real attacks** | OSV `MAL-` advisories, registry takedowns, published research datasets, CT logs, zone diffs | positives for intent and detection |
| **LLM harvesting** | names many models invent for common tasks | checked against the lexicon for non-existence |
| **People and agents** | review-queue answers, proposals, feedback | gated ([tokenizer.md](tokenizer.md#human-input)) |

Every pair records its teacher. Training weights teachers separately, and evaluation reports each
kind's accuracy per teacher, so a simulator that drifts from real behaviour shows up.

## The coverage matrix

Coverage is measured, not claimed. The store keeps a **coverage matrix**:

```
cell = (class, kind, resource)        e.g. (Package@pypi, voice.mishearing, en)
     → teacher pairs, observed pairs, real attacks, gold cases,
       typo hit-rate@N, correction top-1, detect recall, last evaluated
```

`resource` is `—` for kinds that use none (identity and most structure kinds). The metrics are
computed per bundle on held-out data only, never on training pairs:

- **typo hit-rate@N**: the share of the cell's held-out `(source, variant)` pairs whose variant is
  in the top N of `generate` for that source and kind;
- **correction top-1**: the share whose source is the first result of `correct` on the variant;
- **detect recall**: the share of the cell's gold positives flagged at the scenario's policy
  threshold, reported with the false positives on the cell's hard negatives.

Each metric is reported per evaluation source (teacher, simulator, observed, real attack, gold).
A cell is **covered** only when it has observed, real-attack or gold evaluation data and passes on
it. A cell evaluated only on simulator or agent pairs shows its metrics marked `synthetic` and
counts as uncovered, however well it scores, and its kinds cannot become active
([mcp.md](mcp.md#proposing-a-new-kind)). Identity cells report their `unknown` rate beside recall.

- `urlinsane analyze coverage` (and the MCP `analyze` tool) shows it, filterable by class, channel or
  resource.
- **Empty or weak cells drive the loop.** A cell with no data schedules its simulator or collector.
  A cell with data but low recall raises review items and gold cases. That is the active-learning
  loop in [orchestration.md](orchestration.md), pointed at coverage.
- **The Go baseline is a column.** Each cell records whether the Go teacher covers it, so the
  matrix shows plainly where the Rust engine already goes beyond Go, and by how much.
- **Sampling budget.** Classes × kinds × resources grows multiplicatively. A request's sample
  budget is split across kinds by prior × cell quality. The split is computed when the bundle is
  built and pinned in it, not at run time, so a large catalogue does not slow `generate`, output
  does not depend on the machine, and the exhaustive option stays opt-in.

## Why the architecture absorbs this without code

| To add | You add | Code change |
|---|---|---|
| a class or ecosystem | split grammar, roles, lexicon view, existence collector, seed names | a collector, if no existing one reads its index; a manifest or lockfile parser, for `scan` |
| a kind | a `kind` row (and a constraint query, if constrained) | none; learned at the next training run |
| a resource (layout, language, script) | its table or word lists | none; the shared model serves until an adapter is warranted |
| a channel | an expert key and a simulator or collector | a simulator, if one is needed; the expert reuses the editor shape |
| a teacher | a collector and a manifest | the collector |
| an identity check | an `identity_field`, a `confirm_query`, and the lexicon facts it reads | none, if the facts exist |

The kernel, the pipeline, the two architectures and the services do not change. That is the point
of the microkernel and of declaring kinds, classes and roles as data.

## Open questions

- Licences for other tools' outputs, and for OCR and speech models used as simulators.
- Where to find observed or real-attack data for simulator-only channels (touch, voice, OCR), so
  their cells can become covered.
- Which LLMs to harvest hallucinations from, and how often.
- Identity-level kinds need live facts (ownership history, ref history). Some registries do not
  expose them.
- Bundle size as classes multiply: per-scenario bundles carry only their classes' views and experts.

## See also

- [algorithms/](algorithms/README.md): the 32 teacher algorithms, the seed rows of the catalogue.
- [networks.md](networks.md): the editor, experts and the generative mode.
- [tokenizer.md](tokenizer.md): classes as data.
- [lexicon.md](lexicon.md): roles, existence and facts per class.
- [detection.md](detection.md): identity-level checks in `detect`.
- [orchestration.md](orchestration.md): teachers as collectors, and coverage-driven collection.
