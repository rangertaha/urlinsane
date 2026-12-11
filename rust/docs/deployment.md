# Deployment: client, daemon, and bundles

urlinsane-rs ships as two binaries — the daemon **`urlinsaned`** and the thin client
**`urlinsane`** — plus a self-contained **bundle** that needs neither. Both the client and MCP
agents reach detection through one `Backend` trait, so the same client code runs against a shared
daemon or against a pinned, read-only bundle with no daemon and no database.

![Deployment topology](diagrams/deployment.svg)

## The daemon — `urlinsaned`

The daemon is the stateful half. It **hosts** the store, the models, the collectors and the
closed learning loop, and it **serves** detection to everyone else:

- Serves the `proto` API — **gRPC or HTTP+JSON** — and the **MCP** server (via `rmcp` 3.x,
  targeting the MCP spec dated 2026-07-28; stdio transport, with streamable HTTP as a feature).
- Runs the **scheduler** and the job queue that drive collection and the
  collect → ingest → train → evaluate → promote lifecycle.
- Owns the store: SurrealDB, embedded by default or a remote server so many workers and agents
  share one store.

Start it with `urlinsaned serve`. Administration happens **over the API**, not by reaching into
the box:

- `db …` — seed, sync a registry, import a corpus, migrate.
- `collect` — run a collector now.
- `run` / `jobs` — trigger and inspect lifecycle jobs.
- `train` — build a training set (a query over the store) and train a candidate.
- `promote` — publish a candidate as a new immutable bundle version, subject to the gold-set gate.
- `bundle` — assemble a self-contained detection bundle.

## The client — `urlinsane`

The client is **thin**. It parses inputs, calls a backend, and formats results:

- `scan <path>` — parse manifests/lockfiles and detect over the full tree. CI-friendly: exit
  codes plus `--fail-on <severity>`.
- `check <registry:name>` — one name against the protected set.
- `generate` — likely variants of a name.
- `predict` — next variants from a name's history (temporal).
- `parse` — print a name's tree; `teach parse` submits a correction (proxied to the daemon).
- `analyze` — saved queries (quality, coverage, trends).
- `watch` — follow new-publish feeds.
- `exec <component>`, `bench`, `replay <run>` — run one operator or network alone, benchmark a
  component or task, or re-run a recorded run; `--profile` on any verb prints the plan with time
  and item counts per node ([performance.md](performance.md#running-components-alone)). These are
  read-only and work against a pinned bundle or, chosen explicitly, the daemon's live models.
- `inspect <run> [--node <id>]`, `diff <runA> <runB>` — review a run's inputs and outputs per
  node, or compare two runs or bundles node by node. Inputs and outputs are kept only for runs
  made with `--capture` or sampled, with a retention limit
  ([performance.md](performance.md#reviewing-inputs-and-outputs)).

Two flags steer every verb:

- `--scenario <name>` picks the scenario bundle (classes, sources, context, task, policy, gold
  set).
- `--backend daemon://… | bundle:<path>` picks **where** detection runs.

Output is **text, JSON-lines, or SARIF**. Admin and teach verbs (`db…`, `collect`, `run`, `jobs`, `train`,
`promote`, `bundle`, `teach`) are **proxied to the daemon** over the proto API — the client never trains
or collects itself.

## The `Backend` trait

Both deployment modes sit behind a single abstraction, `Backend`, with two implementations:

- **remote daemon** (`daemon://…`) — forwards requests to `urlinsaned` over the proto API.
- **embedded bundle** (`bundle:<path>`) — loads a pinned detection bundle into the client process
  and serves detection locally.

The client, the MCP tooling and CI are written once against `Backend`; swapping where a scan runs
is a flag, not a code change.

## Serving is not training

**The daemon owns training, collection and analysis.** Detection, by contrast, is served either
from the daemon **or** from a self-contained bundle. This split means **CI never needs
SurrealDB**: a pipeline that only scans pulls a bundle and runs.

## Pinned, immutable bundles

A `--fail-on` gate must be reproducible, but the learning loop keeps changing the models. The
bundle resolves the tension:

- A **detection bundle** is a pinned, **read-only, immutable, versioned** package of the **trunk,
  editor, experts, tries (vocabularies and protected names), FST lexicon snapshots, thresholds and
  scenario**. Output is deterministic for a given bundle.
- CI pins a version: `urlinsane scan --backend bundle:v3 --fail-on high`. The same bundle gives
  the same findings on every run — ideal for **CI and air-gapped** use.
- The loop builds *candidate* bundles; `promote` publishes a new immutable version (never mutating
  an existing one). Upgrading a gate is bumping the pinned version on purpose.

## See also

- [architecture.md](architecture.md) — layers and crate layout, including the `proto` and
  `Backend` crates.
- [orchestration.md](orchestration.md) — the collectors, scheduler and lifecycle the daemon runs.
- [mcp.md](mcp.md) — the agent-facing interface the daemon hosts.
