# The keyboard model: layers, slips and weights from known typos

The keyboard expert turns one intended keystroke into the keystrokes a person actually makes. A
keyboard is not one grid of characters. It is a grid of **keys**, and each key produces a different
character on each **layer**: the base layer, Shift, Caps Lock, AltGr, their combinations, and dead
keys that compose with the next key. Many real typos are **layer slips**: the finger hits the right
key on the wrong layer. Others combine a wrong key with a wrong layer.

This page defines that space, how the expert generates typos over it, and how each slip is
**weighted from known typos** rather than assumed equally likely.

![Keyboard layers and weighting](diagrams/keyboard.svg)

## The layers

The keyboard data comes from the 203 layouts the Go version ships (`pkg/kb`). Each key there
records its output on eight modifier states:

| Layer | Example key `2` on US | `2` on German (QWERTZ) | `2` on French (AZERTY) |
|---|---|---|---|
| Base | `2` | `2` | `é` |
| Shift | `@` | `"` | `2` |
| Caps | `2` | `2` | `2` (on some variants) |
| AltGr | — | `²` | `~` (dead) |
| Shift + AltGr, and the Caps combinations | rarely used | | |

The Caps row is what Windows does. The Go data does not store Caps for most keys and falls back to
"Caps acts as Shift" (`kb.Key.Text`), which gives `@` for Caps+`2` on US and `"` on German. The
Rust key table stores the Caps layer explicitly instead of inheriting that fallback.

The layout data also marks **dead keys** (`´`, `^`, `¨`, `~`): pressing one produces nothing until
the next key, which it composes with. Touch keyboards have their own layers (letter page, number
page, symbol page, long-press accents), which the separate `touch/<layout>` expert models
([coverage.md](coverage.md#new-channels)).

A keystroke is therefore a pair `(key, layer)`. The character a person meant to type, and the one
they produced, are each the output of some `(key, layer)` on the layout.

## The slip space

For an intended character `c`, typed as `(k, l)` on layout `L`, the expert considers these slips:

| Slip | What happens | Example |
|---|---|---|
| **Neighbour** (same layer) | a nearby key on the same layer | `reqwest` → `reqeest` |
| **Layer miss** (same key) | Shift, AltGr or the dead key not applied, or applied by mistake | US `_` → `-`, `@` → `2`, `:` → `;` |
| **Neighbour on another layer** | a nearby key, and the wrong layer | US `@` (Shift+2) → `#` (Shift+3) or `3` |
| **Held modifier** | Shift held into the next key, or released too early | `HEllo`; case-insensitive classes fold this away |
| **Caps Lock inversion** | a whole run on the inverted case layer | `pASSWORD`; matters only in case-sensitive classes |
| **Dead-key slip** | the dead key is dropped, doubled, or composes with the wrong letter | `é` → `e`, `´e`, `´´e` |
| **Insert, double, double-replace** | the keystroke is repeated, or an extra key on any layer | `lodash` → `lodsash`, `google` → `gopgle` |
| **Layout confusion** | the text is typed on a different layout than the user expects | US keystrokes on AZERTY: `paypal` → `pqypql` |

Layer slips produce characters that a neighbour-only model never reaches, and some of them are
exactly the separators and digits that registries care about:

- US: npm's `string_decoder` typed with Shift missed on `_` gives `string-decoder`, a different
  npm name. This is a keyboard cause for a separator change, and links the keyboard channel to
  [sep](algorithms/sep.md). On PyPI the same slip is harmless: `python_dateutil` and
  `python-dateutil` are one project under PEP 503, so the registry-identity filter drops it.
- French AZERTY: digits need Shift, so a missed Shift turns `7zip` into `èzip` and `1password` into
  `&password`.
- German QWERTZ: `@` is AltGr+Q, so a missed AltGr turns `name@example.com` into
  `nameqexample.com` in the `Email` class.

## Generating permutations through the layers

The keyboard expert works in two directions, like every expert ([networks.md](networks.md)).

- **Typo direction.** For each character, the expert's pointer head scores every `(key, layer)` of
  the layout, plus the dead-key outcomes. Its kinds are substitute, insert, double-replace, layer
  miss and dead key over `(key, layer)` rows; omission, repetition and transposition ([co](algorithms/co.md),
  [cr](algorithms/cr.md), [cs](algorithms/cs.md)) come from the class editor (`edit.omit`,
  `edit.repeat`, `edit.transpose`) and are merged into the keystroke view below. The candidate space is
  each `(k', l')` with `k'` within the strike radius of `k` (or `k` itself) on any of the layout's
  layers, so a slip on another layer is one decode step, not a special case. The decoder samples
  slips for a name with a cap on slips per name (default 2) and beam search across positions. The
  outputs are the **permutations of typos through the layers**, ranked by probability.
- **Correction direction.** Given a struck character, the expert scores the intended `(k, l)`. The
  same weights and priors serve both directions.
- **Masks.** The class charset masks outputs: `Domain` allows letters, digits and hyphens, and
  `Package@npm` allows lowercase letters, digits, `-`, `.` and `_`. Layer slips that produce a
  character the class forbids are dropped, or counted as a typo that would fail to install, which
  is itself evidence of an accident.

The key table each expert reads now carries one row per `(key, layer)` output, with geometry
(position, row, column, finger, hand), the layer, whether it is dead, and what it composes. A new
layout is still just this table.

## Weighting slips from known typos

The Go teacher treats every neighbour as equally likely. Real typing is not uniform: same-row
neighbours beat diagonal ones, some fingers slip more, Shift is missed far more often than AltGr is
added, and each layout has its own habits. The expert learns those weights from **known typos**, in
four steps.

1. **Collect known typos** with their keyboard context:
   - mined human typo → fix pairs ([data.md](data.md)), with the layout inferred from language and
     locale;
   - package install errors and registry "did you mean" logs where public (`pip install reqeusts`
     followed by `requests`);
   - consented keystroke datasets (key positions, timings, backspaces), which show the struck key
     directly;
   - confirmed accidental squat findings from the review queue, only where both names are public
     ([decisions](decisions.md) #35).

   Birkbeck and the gold-set names stay held out for evaluation, and a per-layout split of the
   observed typos is kept out of the counts for the calibration check in step 4. Real attacks are
   kept apart, since they are intentional, not slips.
2. **Align each pair to keystrokes.** The alignment head turns each pair into edit operations, and
   each substitution or insertion becomes `(intended key, intended layer) → (struck key, struck
   layer)` on a layout. When the layout is unknown, it is inferred as a mixture: `P(layout | pair) ∝
   P(layout | language, locale) × P(pair | layout)`, so a pair that only makes sense on AZERTY counts
   towards AZERTY.
3. **Count and smooth.** The aligned slips fill confusion tables per layout: substitutions by key
   and layer, layer-miss rates per modifier, insertion and double rates, and dead-key outcomes. Raw
   counts are sparse, so they are smoothed hierarchically:

   ```
   layout counts  ←  layout-family counts (all QWERTY, all AZERTY, …)
                  ←  geometric prior (distance, same finger, same hand, row, layer)
                  ←  the Go teacher's uniform neighbour prior
   ```

   A layout with many observations uses mostly its own counts. A rare layout leans on its family and
   on geometry. The geometric prior's parameters are themselves fitted to the pooled counts.
4. **Use the weights** in four places:
   - as a **log-prior bias** on the expert's pointer head, so even before training the expert ranks
     likely slips first;
   - as **sample weights** for the teacher's pairs, so a uniformly generated slip that people rarely
     make carries little weight in training;
   - as a **calibration check**: the trained expert's slip distribution is compared with held-out
     observed counts per layout, and a large divergence fails evaluation;
   - as **evidence** in findings: "`reqyests` is a `u` → `y` slip seen in 1 of 30 observed typos of
     `u` on US layouts" or "a missed Shift on `_`, the most common layer slip on US layouts".

The weights are data: a `keyboard_prior` record per layout and family, versioned with its source
counts and stored with the expert's model card. They are refreshed in the learning loop as new
observed typos arrive, and each `(keyboard kind, class, layout)` cell of the
[coverage matrix](coverage.md#the-coverage-matrix) shows how many observed slips back it.

## Keystroke sequences and incorrect/correct patterns

The keyboard expert works in keystrokes, so it can explain every typo as **what was meant** and
**what was pressed**. Each output is a ranked typo together with two keystroke sequences and the
pattern that turns one into the other.

```
name: string_decoder (npm)     layout: US (kbdus)       probabilities illustrative

rank  typo              p      correct keys → pressed keys             pattern                     kind
1     string-decoder    0.21   Shift+[-]    → [-]                      Shift missed on "_"          keyboard.layer_miss
2     strnig_decoder    0.09   [i][n]       → [n][i]                   keys swapped, same hand      edit.transpose (class editor)
3     string_decider    0.05   [o]          → [i]                      left neighbour, same row     keyboard.substitute
4     string__decoder   0.03   Shift+[-]    → Shift+[-] Shift+[-]      key repeated                 edit.repeat (class editor)
```

- **Typo direction, ranked.** For a name, the keystroke view returns its likely typos (the expert's,
  merged with the class editor's omissions, repetitions and transpositions) in order of
  probability. Each comes with the intended keystroke sequence, the pressed sequence, and the
  slip's type: neighbour, layer miss, neighbour on another layer, held modifier, dead key, insert,
  double, or transposition across hands.
- **Correction direction.** For an observed typo, the expert returns the likely correct keystroke
  sequences, ranked. For example, `èzip` on a French layout corrects to `Shift+[7] [z][i][p]` =
  `7zip`, with the pattern "Shift missed on a digit".
- **Patterns as data.** The same slips recur across many names. Recurring pairs of correct and
  incorrect keystroke fragments are mined from the aligned known typos into a **pattern library**
  (`pattern` records at the keystroke level, per layout and family, with counts, rank and source
  teachers; the same library holds patterns at every other level, see
  [overview.md](overview.md#the-organising-idea-correct--incorrect-permutations) and
  [decisions](decisions.md) #37). Some
  examples:
  - `Shift+[-] → [-]`: `_` becomes `-` on US layouts;
  - `[i][e] ↔ [e][i]`: an alternating-hand transposition;
  - `Shift+[digit] → [digit]` on AZERTY: digits become `& é " ' ( - è _ ç à`.

  The library serves as:
  - **rules** that apply to any name containing a pattern's correct side, giving ranked typos even
    for names never seen in training;
  - **features** for the expert;
  - **evidence** in findings ("pattern 3 of 412 on AZERTY").
- **Typo risk per name.** Summing the pattern probabilities over a name's keystrokes gives how
  mistypable the name is on each layout, and which positions are risky. This helps a protection
  scenario decide which typos to pre-register first. It also lets someone choosing a new package or
  domain name pick one that is hard to mistype.
- **Where it is exposed:** `urlinsane keystrokes <name> [--layout]` and the MCP `keystrokes` tool
  ([mcp.md](mcp.md)) return the ranked typos with their keystroke sequences and patterns, the
  correct sequences for an observed typo, and the per-position risk.

Patterns and weights reinforce each other. Patterns are counted from the same aligned known typos
that give the smoothed weights, and the expert is trained to reproduce the pattern ranking where
data is dense and to generalise by geometry where it is sparse.

## Shortcuts: chord typos and suggestions

A shortcut is a **chord**: a set of modifiers plus one key, such as `Ctrl+Shift+P` or `Cmd+W`. The
layers above extend to the non-text modifiers (Ctrl, Alt/Option, Cmd/Super, Fn), so a chord is one
`(key, modifier set)` keystroke, scored by the same pointer head and weighted by the same
`keyboard_prior`. Chords are the `Shortcut@<program>/<os>` class ([decisions](decisions.md) #36),
with the `MODIFIER`, `KEY`, `CHORD` and `ACTION` roles of its keymap view
([lexicon.md](lexicon.md#keymap-views-for-shortcuts)).

**Context.** What a chord does depends on three things: the OS (Windows, macOS, Linux desktop),
the keyboard layout, and the program's keymap (VS Code, JetBrains, browsers, terminals and shells,
vim and emacs, Office). Programs bind a chord either by **character** or by **key position**, and
that changes what it does on another layout. On German QWERTZ, `Z` and `Y` swap places, so a
position-bound `Ctrl+Z` is pressed where the user sees `Y`; and `/` is Shift+7, so `Ctrl+/` needs
Shift or is unreachable as bound.

**Typo direction, ranked.** For an intended chord, the expert returns the likely mis-chords:

| Slip | Example |
|---|---|
| modifier missed or extra | `Ctrl+Shift+V` → `Ctrl+V` |
| neighbour key | `Cmd+W` → `Cmd+Q` |
| OS-habit swap | `Ctrl` ↔ `Cmd` when moving between Windows and macOS |
| layout remap | a position-bound chord typed by character, or the reverse |
| chord order and timing | the key lands before the modifier, so the bare key is typed (a modifier miss) |

Each mis-chord is resolved through the program's keymap to the **action** it actually triggers,
and ranked by probability. Each also carries a **consequence**: a mis-chord that triggers a
destructive action (quit, close tab or window, delete, paste-and-run in a terminal) is flagged
high-risk. The flag is **policy** ([decisions](decisions.md) #10), a per-organisation list of
actions and severities, not a model output; the model only gives the probability and the action.

**Correction and suggestion direction.** For an intended action, OS, layout and program, the
expert returns the correct chord or chords, and the risky neighbour chords around them. For an
observed mis-chord, it suggests the chord that was meant.

**Collisions.** Over a whole keymap, the same scores show which shortcuts on a layout are easy to
mistype into a destructive one. This serves keymap design, and warning users before they bind a
chord next to `Quit`.

**Data.** Keymaps are `keymap` records (program, OS and version; chord → action, each binding marked
character-bound or position-bound). A record has no layout: the layout enters at query time, and
decides which physical key a character-bound chord lands on. They are collected
from public sources: programs' default keybinding files and published shortcut lists. Known
shortcut slips come from public reports and consented data only. A **user's own keybindings** are
private: they are scenario data in the scenario-scoped layer ([decisions](decisions.md) #35), and never
enter a shared view, a training set or another scenario's bundle.

**Kinds.** `keyboard.chord_modifier`, `keyboard.chord_neighbour`, `keyboard.chord_os_swap` and
`keyboard.chord_layout_remap`, all experimental ([coverage.md](coverage.md#the-kind-catalogue)).
`urlinsane shortcuts` and the MCP `shortcuts` tool expose both directions, and the MCP tool also
the collision report ([mcp.md](mcp.md)).

## Context that changes the weights

- **Device:** desktop typing uses this expert; touch typing uses `touch/<layout>`. When the device
  is unknown, both run and their outputs are merged by probability.
- **Language and locale** give the prior over layouts, so a German user's slips are weighted by
  QWERTZ habits first. A scenario that knows its users' layouts declares them, and the declared
  layouts replace the inferred prior.
- **Where the name was typed** (a terminal, a browser address bar, a manifest edited in an IDE with
  autocomplete) shifts the mix between slips, autocorrect and recall. This is a `Context` feature
  when known.
- **Case sensitivity of the class:** held-Shift and Caps Lock slips matter only where case is
  significant (some usernames, passwords in the gated credential application). Elsewhere
  canonicalisation folds them away, and they are not generated.

## Kinds

The layer work refines the existing keyboard kinds and adds three; shortcuts add four chord kinds:

| Kind | Status | Source |
|---|---|---|
| `keyboard.substitute`, `keyboard.insert`, `keyboard.double_replace` | active ([acs](algorithms/acs.md), [aci](algorithms/aci.md), [rar](algorithms/rar.md)) | Go teacher, now over all layers |
| `keyboard.layer_miss` | experimental | layer data + observed slips |
| `keyboard.dead_key` | experimental | layer data + observed slips |
| `keyboard.layout_confusion` | experimental | layout pairs + observed slips |
| `keyboard.chord_modifier`, `keyboard.chord_neighbour`, `keyboard.chord_os_swap`, `keyboard.chord_layout_remap` | experimental | keymaps + observed shortcut slips ([shortcuts](#shortcuts-chord-typos-and-suggestions)) |

Each new kind starts experimental, trained at low weight, and becomes active through evaluation and
`promote` ([coverage.md](coverage.md#the-kind-catalogue)).

## Evaluation

- Typo hit-rate@N and correction top-1/top-5 on held-out observed typos, **per layout and per
  layer**, so a model that only learned US base-layer slips shows its gaps.
- KL divergence between the expert's slip distribution and held-out counts per layout.
- Recall of the Go teacher's outputs, which stays a floor (teacher-variant recovery).
- Coverage of layer slips that produce registry-significant characters (`-`, `_`, `.`, digits).

## Open questions

- Which consented keystroke datasets are usable, under what licence, and whether keystroke timing
  is worth modelling at all.
- How far to trust layout inference from language and locale alone.
- Whether `keyboard.layout_confusion` should be its own kind or a context switch on every keyboard
  kind.

## See also

- [algorithms/acs.md](algorithms/acs.md), [aci.md](algorithms/aci.md), [rar.md](algorithms/rar.md):
  the teacher's keyboard kinds.
- [networks.md](networks.md): the expert's shape, and resource conditioning.
- [coverage.md](coverage.md): the touch channel and the coverage matrix.
- [data.md](data.md): observed typos and the consent rules for keystroke data.
