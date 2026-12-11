# Temporal variant prediction

Beyond generating and detecting variants, the engine has a **temporal** direction: given a name's
*history* of variants over time, it predicts the **next** likely ones. Names drift — `tool` becomes
`tool2`, then `tool-ng`, then `tool-official` — and that drift has structure a model can learn.

The class **editor in sequence mode** (L2, autoregressive over an ordered history of edit scripts)
learns these trajectories and emits the next likely variants with probabilities. It is the same confusability engine viewed along the time
axis rather than across a single name.

![Temporal prediction](diagrams/temporal.svg)

## The `predict` service

`predict` takes a name's ordered variant history (the L1 `history` relation) and returns the **next
likely variants with probabilities**. It runs the class editor with the history of
**edit scripts** as its source (the sequence mode, see [networks](networks.md#architecture-2-the-editor)),
reads `P(next edit | history)`, applies the edits to the latest name tree, and ranks the results. Two applications sit on top of it — one in the default supply-chain build, one a
gated capability.

## Supply-chain application: name-drift

The primary application is **package name-drift**. When a package is flagged or taken down, its
authors (or its attackers) tend to resurface under a predictable next name. `predict` forecasts where a
flagged or taken-down package name is **most likely to drift to next**, so a defender can **pre-register
or pre-block** those names before they are used — closing the squat ahead of the attacker rather than
chasing it afterwards. This runs in the default build and needs no special capability. Its training histories come from
the real-attack teacher: advisories and takedowns that link one actor's successive package names
([coverage.md](coverage.md#more-teachers)), so it is only as good as that linkage.

## Credential application (gated, scoped)

The same sequence mode, in a separate `Credential` editor, can also predict how a **credential** mutates over time — the same learned
drift, applied to password-rotation patterns. This is a deliberately **gated, scoped** application
with **hard guardrails**. Every one of the following constraints holds:

- A `Credential` class trains **only on public breach corpora**, never on any identified person's
  accounts or non-public source.
- It learns **mutation patterns, not a lookup**: it is built from **(old→new) pattern pairs** with
  **per-user identifiers dropped at ingest** — **no plaintext tied to an identity**.
- The `predict` service **requires the operator to supply a password they already hold**.
- It **refuses without an explicit authorisation acknowledgement**.
- It **never targets a named individual**.
- The supplied password is **never written** to the store, the lexicon, a `signal` record, a `run`
  record, a trace or a capture: runs of the credential module record only timings and counts, and
  `capture` is refused for it ([performance.md](performance.md#reviewing-inputs-and-outputs)).
- It is **for blocking/reset on operator-controlled accounts** only.

### A kernel capability

The credential application is a **kernel capability**, enforced by the microkernel's capability-grant
boundary rather than by convention:

- a **separate module crate**,
- with its **own store namespace**,
- **dispatched only when the active scenario holds that capability**, and
- **absent from the default supply-chain build**.

Because the crate is absent from the default build, a supply-chain deployment never even links the
credential module; and where it is built in, dispatch by capability keeps it from running without
the grant.

## See also

- [detection.md](detection.md) — the inverse direction and the supply-chain scenario.
- [scenarios.md](scenarios.md) — the generic engine and how a scenario declares its capabilities.
- [kernel.md](kernel.md) — capability grants and dispatch-by-capability, the boundary that gates the
  credential module.
