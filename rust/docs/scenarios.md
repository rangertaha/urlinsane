# Scenarios: one generic engine

urlinsane-rs is a **generic confusable-name engine**. It learns, generates, predicts and
detects *variants of any named string*, and is agnostic to what the strings actually are. A
package name, a domain, a username, a container image and a password mutation are all just
named strings to the core; the engine works the same way on each:

- **Forward** — generate the likely typos of a protected name, to find or pre-register them.
- **Inverse** — given a name, correct it to what it was probably meant to be,
  `P(kind, intended | observed, context)`, against the protected names, then check forward with
  `P(variant | target, kind, context)`. This is detection.
- **Temporal** — given a name's history of variants over time, predict the next ones.

A **scenario** layers onto that engine as a **declarative definition**. It is config, not code. A
scenario supplies seven things and nothing else:

| Part | What it declares |
| --- | --- |
| **Classes** | which string classes are in play (e.g. `Package`, `Domain`), the protected set, the internal (private) names and registries the identity checks protect, and for a new class its split grammar, roles, lexicon view and seed names ([tokenizer.md](tokenizer.md#what-each-extension-costs)) |
| **Data sources** | which collectors feed it (registry sync, whois, profile feeds, …) |
| **Context features** | what the models condition on (ecosystem, target set, co-occurring deps, script) |
| **Task** | the services it runs: `generate`, `detect`, `predict`, `watch` |
| **Policy** | thresholds, severities, allowlists, `--fail-on` — tunable without retraining |
| **Gold set** | the frozen positives/hard-negatives that gate promotion |
| **Capabilities** | which gated modules it may dispatch (for example `Credential`), granted by the kernel ([kernel.md](kernel.md#capability-grants-as-the-security-boundary)) |

Because a scenario is declarative, **adding one is config plus maybe a collector — never an
engine change.** The kernel, the L2 networks, the L3 lexical experts, the L4 class models and the L5
services are shared and unchanged across every scenario. `--scenario <name>` selects the definition
at the interface; the engine underneath is identical.

![Engine and scenarios](diagrams/scenarios.svg)

## The flagship and its siblings

**Supply-chain attack detection is the flagship scenario.** It protects dependency names across
ecosystems: it classes names as `Package`, `Repository`, `ContainerImage` and `CiAction`, syncs
popular names and metadata from registries, detects confusable dependencies in manifests and
lockfiles, and gates CI with `--fail-on`. Its gold set pairs known-bad advisories (e.g. OSV
`MAL-`) against popular-but-legit lookalikes.

Three further scenarios ride the same core:

- **Domain / brand protection** — `Domain`, `Email`, `Unclassed`; whois/DNS/zone sources; generate
  candidate squats to pre-register or block, and detect lookalike registrations.
- **Username monitoring** — `Username`, `ProfileName`, `PersonName`; profile feeds; detect and
  `watch` for impersonation of a protected handle.
- **Defensive credential hygiene (gated)** — the `Credential` class; trains **only on public
  breach corpora**; `predict` next likely password mutations for blocking/reset on
  operator-controlled accounts. It is **capability-gated**, requires an explicit authorisation
  acknowledgement, never targets a named individual, and is absent from the default
  supply-chain build. See the guardrails in [temporal prediction](temporal.md#credential-application-gated-scoped).

## More scenarios on the same engine

The plan covers many more classes than the Go version
([coverage.md](coverage.md#new-classes)). Each scenario below is **data**: classes, collectors,
context, task, policy, gold set and capabilities, as in the table above. None needs an engine change. Each new
class brings its split grammar, roles, lexicon view, existence collector and seed names.

| Scenario | Classes | Kinds that matter most | Sources |
| --- | --- | --- | --- |
| **AI supply chain** | Hugging Face models, datasets and Spaces; Ollama models; MCP servers and registries; agent plugins and skills | leaf and structure squats of `owner/model`; `identity.owner_rename`, `identity.link`; LLM hallucination | hub indexes, MCP registries, takedown lists |
| **Extensions** | VS Code Marketplace, Open VSX, JetBrains, Chrome Web Store, Firefox add-ons | publisher lookalikes (`identity.maintainer`); `identity.mirror` between Marketplace and Open VSX | marketplace indexes and publisher data |
| **IaC, containers and CI** | Docker Hub, GHCR, Quay, ECR Public images; Helm charts; Terraform modules and providers; Ansible Galaxy; GitHub Actions, GitLab CI components, CircleCI orbs, pre-commit hooks | `identity.ref` (moved tags, `latest`); `identity.mirror`; `identity.owner_rename` for actions | registry and Artifact Hub indexes, tag and ref history |
| **Cloud buckets and hosting** | S3, GCS and Azure bucket names; cloud-hosted subdomains; CDN hostnames | leaf and structure squats; unclaimed names a config still points at | existence probes, CT logs |
| **Shortcut safety** | `Shortcut@<program>/<os>`: chords in a program's keymap on an OS and layout | `keyboard.chord_*` mis-chords that trigger a destructive action; correct-chord suggestions ([keyboard.md](keyboard.md#shortcuts-chord-typos-and-suggestions)) | public default keymaps and shortcut lists; a user's own keymap only as private scenario data |
| **Identity and brand** | usernames per platform, emails, organisation and display names, maintainer handles, brand names, app names and bundle IDs | lookalike handles; brand-adjacent generative names (`paypal-checkout-sdk`) | profile feeds, app stores, CT logs |

In **Shortcut safety**, which actions count as destructive (quit, close, delete, paste-and-run in a
terminal) and their severities are **policy**, tunable per organisation without retraining
([decisions](decisions.md) #10); the policy flags near-miss chords of a destructive action.

The supply-chain scenario stays the **flagship**. It takes the package registries first, then the
container, CI and IaC classes, because those are the names a build pulls in. The others follow in
waves ([roadmap.md](roadmap.md)).

## String classes

The engine's class catalogue — any scenario draws from this set:

- **`Package`** — per-registry rules (npm scopes, PyPI PEP 503, Go module paths, Maven
  `group:artifact`).
- **`Repository`** — `owner/name`.
- **`ContainerImage`** — registry/repository/tag.
- **`CiAction`** — `owner/action@ref`.
- **`Extension`**, **`Model`**, **`Dataset`**, **`McpServer`**, **`Bucket`**, **`Chart`**,
  **`Module`** (IaC) — the classes added by the scenarios above
  ([coverage.md](coverage.md#new-classes)).
- **`Domain`** — labels + public suffix.
- **`Username`** — handles.
- **`Email`** — `local@domain`.
- **`ProfileName`** — display names.
- **`PersonName`** — human names.
- **`Id`** — opaque identifiers.
- **`Shortcut`** — keyboard chords per program and OS (`Shortcut@<program>/<os>`).
- **`Credential`** — password-mutation patterns (**gated**).
- **`Unclassed`** — the fallback class for anything no other class fits (not the `Entity` record).

![One class model: trunk, editor, tries and expert resolver](diagrams/model-composition.svg)

Each class owns its own split grammar, roles, lexicon view and reassembly. Its trunk and editor
are its class family's shared models, conditioned on the class, plus a per-class adapter where its
coverage cells show the family model is weak ([decisions](decisions.md) #30). Canonicalisation, registry rules included, stays
the one audited kernel module. The supply-chain classes come first.

## Serving and reproducibility

Policy is separate from the model: a scenario's thresholds, severities, allowlists and
`--fail-on` are declarative and auditable, tunable without retraining. Promotion of a candidate
model may never regress the scenario's frozen gold set.

## See also

- [architecture.md](architecture.md) — the layers and crate layout the engine is built from.
- [detection.md](detection.md) — how the flagship supply-chain detection works end to end.
- [deployment.md](deployment.md) — picking a scenario and a backend at the interface.
