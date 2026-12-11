# Performance measurement and bug-finding

The engine measures itself. Every plan the kernel runs records how long each operator took, how much
it processed, and what it produced. Those records serve three uses: making execution faster,
finding and reproducing bugs, and stopping regressions before a bundle is promoted.

Measurement is part of the kernel's mechanism, not an add-on. Because every request is a DAG of
operators, one instrumentation point (the scheduler) covers every task, class and kind.

## What is measured

| Level | Measurements |
|---|---|
| **Request** | task, class, scenario, bundle version, seeds, input hash; end-to-end latency; names per second; candidates generated, corrected, kept; findings by severity |
| **Operator** (each DAG node) | queue wait, run time, batch size, items in and out, cache hit or miss, errors and retries, bytes allocated |
| **Neural** | encoder passes, decoder steps per item, beam width used, trie-mask time, expert routing counts, tokens per second, padding waste in batches |
| **Store** (daemon) | SurrealDB query latency per saved query, rows read, vector index latency, lexicon lookups, FST lookups (bundle) |
| **Resources** | peak memory, threads busy, CPU and GPU utilisation, model load time, bundle size |
| **Training** | steps per second, examples per second, loss curves, data-loading stalls, evaluation time |
| **Quality** (joined to the above) | per coverage cell: typo hit-rate@N, correction top-1, detect precision and recall, false positives on the gold set |

Quality sits beside speed on purpose. A change that makes `detect` twice as fast but drops recall in
one coverage cell is a regression, and the same records show both.

## How it is measured

- **Spans per operator.** The scheduler opens a `tracing` span for each node it runs, tagged with
  the operator, module, class, kind and batch. Spans export to OpenTelemetry when a collector is
  configured, and are summarised into metrics otherwise.
- **Metrics.** The daemon serves a Prometheus endpoint: latency histograms per task and operator,
  throughput, cache hit rate, queue depth, and model and bundle versions as labels.
- **Run records.** Every request writes a `run` record with its per-node `op_span` summaries (see
  [data.md](data.md)). In bundle mode there is no store, so `--record <file>` writes the same records
  as JSON lines. The HMAC key for their hashes comes from the CI environment
  (`URLINSANE_RECORD_KEY`); without it, records store no input hashes and replay needs the caller's
  inputs.
- **Profiling on demand.** `urlinsane --profile` prints the plan as a tree with time and item counts
  per node. `urlinsane explain --trace <run>` shows which operators produced a finding. CPU
  flamegraphs and allocation profiles are produced by the benchmark harness, not in production.
- **Benchmarks.** A fixed benchmark suite runs per operator (micro) and per task (macro) with
  `criterion`:
  - parse 100k names per class;
  - `generate` for 1k protected names;
  - `check` of a single name;
  - `scan` of fixed lockfiles with 100, 1k and 10k dependencies;
  - trie-constrained decoding against a 1M-name protected set;
  - lexicon FST lookups at full npm scale.

  Results are stored in a `bench` record per commit and bundle.

## Running components alone

Every operator is a pure function of its inputs, so any part of the engine can run on its own. The
kernel compiles a **one-node plan** (or any sub-plan) exactly as it compiles a full request: same
dispatch, same spans, same run record. This is how people and agents test, measure and debug a
single network.

- **What can run alone:** any operator or network in the bundle. For example, the parse heads on a
  name; the editor in typo, correct or generative mode with a chosen kind, beam width and trie; one
  lexical expert; a trie decode; a lexicon lookup; the intent head on a pair; the judge stage on a
  candidate and target.
- **Sub-plans:** a chosen chain of operators, such as parse → edit without judging, or correct →
  forward check, so a stage can be measured in isolation from the rest.
- **Benchmarks on demand:** any component or task over a fixed or supplied input set at chosen
  batch sizes, returning p50/p95/p99 latency, throughput, peak memory, cache hit rate, and the
  comparison with its budget and its last `bench` record.
- **From where:** the CLI (`urlinsane exec <component>`, `urlinsane bench`, `urlinsane replay`,
  `urlinsane --profile`) and the MCP tools `list_components`, `run_component`, `run_plan`,
  `benchmark`, `trace` and `replay` ([mcp.md](mcp.md)).
- **Limits:** runs are capability-gated like everything else, so the gated `Credential` module is
  not callable without its capability. Capabilities come from the daemon's configuration and
  the caller's identity, never from a call's arguments, so a caller cannot select a scenario to
  gain one ([decisions](decisions.md) #34). They are read-only: no training and no store writes beyond their own run and bench records.
  Each call has time, input-size, batch, beam-width and output-size limits, the `exhaustive` option
  is off, and benchmarks run as queued jobs with a per-caller concurrency limit. Runs use a pinned
  bundle, or the live models when that is chosen explicitly.
- **No bulk reads.** A lexicon lookup answers for the names supplied, and a trie decode or open
  `correct` returns at most its result limit. Neither lists a trie or a lexicon view, and the
  protected set and private-registry names (scenario-scoped, [lexicon.md](lexicon.md#provenance-and-safety))
  are returned only to callers that hold the scenario's read capability.

An agent can therefore isolate a slow or wrong step on its own. For example: `trace` a slow `scan`,
see that the correction beam dominates, `benchmark` the editor in correct mode at three beam widths,
and report the trade-off between recall and latency, with no change to any live model.

## Reviewing inputs and outputs

Timings say where time goes. Reviewing inputs and outputs says whether each step did the right
thing. Any run, or any single node in it, can be opened and judged.

- **Capture.** When asked (`--capture`, or `capture: true` over MCP), or on a sample of requests,
  the scheduler records each node's typed inputs and outputs next to its span.
- **Inspect.** `urlinsane inspect <run> [--node <id>]` (MCP `inspect`) shows, at each node:
  - the name tree it received;
  - the edit scripts it produced, with kind and log-prob;
  - the top-k alternatives the decoder weighed, and which trie constrained each step;
  - which expert each leaf edit was routed to;
  - the intent score, the judge decision and the evidence.

  This is the view for questions like "why did `reqeusts` not correct to `requests`?" or "why was
  this flagged?".
- **Compare.** `urlinsane diff <runA> <runB>` (MCP `diff_runs`) compares two runs, or two bundles
  on the same input, node by node: outputs, scores and timings. A diff shows the first node where
  two runs part ways, which is usually where a bug or a regression lives.
- **Judge.** `review_output` marks a node's output or a finding as right or wrong, with a reason.
  The judgement becomes detection feedback, a corrected parse, or a gold-set candidate, through the
  same gated path as the [review queue](tokenizer.md#human-input). It never changes a live model,
  and a judgement on a scenario's private names stays in that scenario and never enters a
  training set ([decisions](decisions.md) #35).
- **Privacy.** Captured inputs and outputs can hold user data (names from private manifests), so
  capture is off by default. It can store hashes instead of names, and has a retention limit.
  Names are short and guessable, and the lexicon is a ready dictionary, so a plain hash is
  reversible: stored hashes, including the run record's input hash, are keyed (HMAC with a
  per-deployment secret). Runs of the gated `Credential` module record no inputs and no captures,
  only timings and counts.

The pieces work together. An agent can `trace` a slow or wrong run, `inspect` the node where it
went wrong, `run_component` on that node with other settings, `benchmark` the options, and
`review_output` to record the case, all without touching a live model.

## Budgets

Each task has a latency and memory budget on the reference CPU machine. The budgets are targets
that measurement checks, not promises. The numbers below are starting points, to be set from the
first measurements (see [roadmap](roadmap.md)).

| Task | Budget (p95, CPU) |
|---|---|
| `check` one name (warm) | 50 ms |
| `scan` 1k dependencies | 5 s |
| `generate` 1 name, top 100 | 200 ms |
| bundle load | 1 s |
| peak memory, default bundle | 1 GB |

Budgets are measured warm, after bundle load, with no network calls: a CLI run in bundle mode pays
the bundle load once on top. The `check` budget is split across the pipeline as a starting point,
so a breach points at a stage: parse (two trunk passes) 5 ms, correction beam over the protected
trie 25 ms, forward check and intent 10 ms, identity checks and judge 10 ms. These assume small
character models (a few transformer layers, a narrow width) with cached decoder state and a beam of
a few tens; larger models or beams must fit the budget or change it.

A budget breach is reported like a failing test: in CI by the benchmark gate, and in the daemon as
an alert.

## Using the measurements to improve execution

- **A cost model for the planner.** The planner reads measured per-operator costs (time per item,
  by class and batch size) and uses them to choose batch sizes and parallel fan-out, and to
  propose beam widths and the split of the sample budget across kinds
  ([coverage.md](coverage.md#the-coverage-matrix)).
  The cost model is data refreshed from `op_span` records, so it tracks the hardware it runs on.
  Only settings that cannot change results (batch size, parallelism) follow the measured costs at
  run time. Beam widths and the sample-budget split change outputs, so the cost model only proposes
  them; they are pinned in the bundle, and a new value goes through `promote` like any other change.
  Results must not depend on batch size, and the test suite checks that.
- **Hot-spot reports.** `analyze performance` ranks operators by total time and by time per useful
  output. An operator that spends much time on candidates the judge stage then discards is a target
  for an earlier filter or a tighter trie.
- **Cache tuning.** Operators are pure functions of their inputs and their models, so their
  outputs can be cached by input hash plus bundle or model version. Hit rates per operator show
  where caching pays.
- **Model-level choices.** Quantisation, smaller experts and beam width are judged on measured
  latency together with the quality metrics of the coverage cells they affect.

## Using the measurements to find and fix bugs

- **Deterministic replay.** A run record holds the bundle or model versions, the seeds and the
  input hash. A run captured with its inputs can be replayed exactly: `urlinsane replay <run>`, and
  a bug report is a run id. Without capture, replay takes the inputs from the caller and checks them
  against the input hash. Because operators never mutate shared state, a single node of a captured
  run can also be replayed alone from its recorded inputs.
- **Contracts checked at runtime.** Every operator declares its invariants, and debug builds and the
  test suite assert them:
  - a generator never returns its input unchanged (an identity edit keeps the string but changes
    the entity) and never returns duplicates;
  - every output passes the class's split grammar;
  - a trie-constrained output is in its trie;
  - the identity filter never drops a distinct registry identity;
  - findings always carry evidence.

  Release builds count violations as metrics instead of aborting.
- **Property tests and fuzzing.** `proptest` checks the invariants over generated names.
  `cargo-fuzz` targets the security-critical, input-facing parts: canonicalisation, the split
  grammars, the manifest and lockfile parsers, and the punycode and IDNA handling.
- **Differential testing against the teacher.** For each Go algorithm, the Rust `generate` must
  recover the teacher's outputs for the test inputs (teacher-variant recovery). `detect` is compared
  with the Go version's verdicts on shared inputs. A disagreement is either a Rust bug or an
  intended improvement, and is recorded as one or the other.
- **Golden outputs per bundle.** The gold set's outputs are pinned per bundle. Any change between
  bundles is a diff that someone must accept.
- **Shadow runs before promote.** A candidate bundle runs beside the live one on the same requests,
  without affecting results. `shadow_diff` records differences in findings, latency and memory. A
  candidate that is slower than budget, or that changes findings outside the expected cells, is
  not promoted ([orchestration.md](orchestration.md)).
- **Anomaly alerts.** Sudden changes in per-operator metrics, such as candidates per name, cache hit
  rate, error rate or the share of corrections that hit the backstop, raise alerts. These often show
  a data or model bug before any user reports it.

## Where it lives

- The **kernel** owns the spans, the run records and the contract checks, because it runs every
  operator.
- **L1** stores `run`, `op_span`, `bench` and `shadow_diff` ([data.md](data.md)).
- **L5** exposes `analyze performance`, `replay` and `trace`. MCP has a `trace` tool
  ([mcp.md](mcp.md)).
- **L5b** runs the benchmark suite and shadow runs as recorded jobs in the lifecycle pipeline.
- **CI** runs the micro and macro benchmarks, the property tests and a fuzzing time budget on every
  change. A regression beyond its threshold fails the build.

## Open questions

- The reference hardware for budgets, and whether budgets differ for daemon and bundle mode.
- How much tracing to keep in production (sampling rate) without slowing hot paths.
- Retention for run records, which can hold user inputs. (How captured names are hashed is settled:
  HMAC with a per-deployment secret, and private names never leave their scenario;
  [decisions](decisions.md) #35.)

## See also

- [kernel.md](kernel.md): the scheduler that emits the spans.
- [coverage.md](coverage.md): the quality metrics per cell that measurements are joined to.
- [orchestration.md](orchestration.md): benchmark and shadow runs in the lifecycle.
- [deployment.md](deployment.md): daemon metrics and bundle-mode traces.
