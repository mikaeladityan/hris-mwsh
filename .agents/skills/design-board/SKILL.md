---
name: design-board
description: 'Renders one offline HTML page: option cards with diagrams or wireframes, the module docs (labeled by owner position), and the plan task graph grouped by position. Use for a visual design choice, before the start bundle, or for "lihat opsinya", "render docs modul", "wireframe", "buka board".'
---

# Design Board

A viewer, not a document. The source of truth stays in `docs/modules/<module>/` and
`docs/plans/`. The board renders them, plus an optional set of option cards, into one HTML file
that the user opens in a browser. The user answers in the terminal.

**Why:** `feature-design` asks at most 5 questions in one batch. A question with a visual
trade-off (state machine, ERD, screen layout) is hard to judge as text. One card per option
with a small diagram makes the choice clear without more questions.

## Render

Run from the repo root. Every input is optional, but pass at least one of the first four.

| Flag | Input |
|---|---|
| `--board <file.json>` | Option cards (`references/board-schema.md`) |
| `--module <docs/modules/<module>>` | Module docs folder; must exist (Standard tier before its docs: omit it). Order: README, ui, api, data, flow (UI-first). Each file shows its owner position |
| `--doc <file.md>` | One extra Markdown doc, for example an ADR in `docs/architecture/`; repeat the flag for more |
| `--plan <docs/plans/<file>.md>` | Plan or plan mini; the task graph comes from its `Depends` column (`scripts/plan-graph.ts`: ids, ranges such as `T1–T7`; other tokens print a warning, L037). The `Owner` column and the `Team mode:` and `Positions:` lines group the graph by position (§Positions) |
| `--open` | Open the page in the default browser |
| `--out <file.html>` | Output path inside `.design-board/` at the repo root; default `<topic>.html` there |

```bash
bun .agents/skills/design-board/scripts/render-board.ts \
  --board .design-board/<topic>.json \
  --module docs/modules/<module> \
  --plan docs/plans/<date>-<topic>.md \
  --open
```

The output is about 5.5 MB because Mermaid is inlined. `.design-board/` must be in the root
`.gitignore`; check it before the first render (`git check-ignore .design-board/x.html`).

## When to use it

| Moment | Inputs | Who looks |
|---|---|---|
| `feature-discovery` step 6 or `feature-design` step 2: a question has 2–3 options with a diagram | `--board` | user, before answering |
| `feature-design` step 7: the design review | `--module` | doc reviewer |
| `feature-plan`: the start bundle (design and plan together) | `--module --plan`, plus `--doc` for each linked ADR | user, every position holder |
| A position holder picks up its tasks (`docs/team.md`) | `--plan` | that holder |
| `frontend-design` or `frontend-ui` before a new screen: compare layouts | `--board` with `wireframe` cards, or `--module` | user |

Render the plan board on every tier, the plan mini included, before the start bundle or the Plan
stop (`feature-plan`). Skip option cards (`--board`) when every question has a plain yes/no answer.

## Option cards (`--board`)

Write `.design-board/<topic>.json`. Schema and a full example: `references/board-schema.md`,
`assets/examples/board.example.json`. Rules:

1. One card per option, 2–3 options per question, one `default` per question.
   Write the board text (questions, titles, summaries, trade-off keys) in Indonesian: it is
   addressed to the user, like the chat batch. Module docs and plans stay in English.
2. A card has one of `mermaid` (ERD, state, sequence, flowchart) or `wireframe`. Keep diagrams
   under 12 nodes. The card shows a difference, not the whole model.
3. `tradeoff` has the same keys on every card of a question (for example Cost, Risk,
   Reversible).
4. Each question carries the rule IDs it decides (`D11`, `FD04`, ...).
5. The board file is temporary. After the user answers, write the chosen option into the module
   docs as usual. Never link to the board from a doc.

The page ends with a reply line, for example `Q1=A Q2=B Q3=default`. Ask the user to reply in
that form.

## Positions

The board shows the positions of `docs/team.md` in hand-off order: SA → ARC → BE / FE → ARC (records) → QA.
Each position has one color (`assets/board.html`, `.pos-*`).

- **Module docs:** each file carries a position badge. `README.md` and `ui.md` are `SA`
  (requirements). `api.md`, `data.md`, and `flow.md` are `ARC` (`scripts/positions.ts`).
- **Plan graph:** one Mermaid subgraph per position, titled with its holder from the
  `Positions:` line. A task without an `Owner` goes to a last group. An `Owner` that is not a
  position code prints a warning. An older plan without the `Owner` column renders ungrouped.
- **Task per posisi:** one table per position under the graph, with buttons that show one
  position or all. A holder uses it as the "my tasks" view.
- **Solo mode** (`Team mode: solo`): every holder shows as `solo`. The groups stay, so the
  hand-off order is still visible.

## Wireframes in `ui.md`

A screen in `ui.md` may carry one `wireframe` fenced block. The board renders it as boxes with
the fixed color tokens in `assets/board.html`. Those tokens do not follow the HRIS palette in
`docs/DESIGN.md`; the board shows layout, not color. Syntax: `references/wireframe.md`. Keep wireframes to layout and
labels: rows, boxes, which button is primary. No colors, no pixel sizes. The frontend skills
build the real screen.

## Rules

- The board never replaces the one-batch rule in `feature-design`. It illustrates the batch.
- Do not commit `.design-board/`. Commit module docs, plan, and `ui.md` wireframes only.
- Do not edit `assets/vendor/`. Versions: `assets/vendor/VERSIONS.txt`. To upgrade, download
  the new `mermaid.min.js`, `marked.umd.js`, and `purify.min.js`, update the file, re-render
  the example, and check that every diagram type in the example still renders.
- Mermaid runs with `securityLevel: "strict"`. DOMPurify is the XSS defense: Markdown HTML
  goes through it (no scripts, event handlers, images, or external URLs). The
  Content-Security-Policy meta tag is a second layer that blocks network loads and so limits
  exfiltration; it allows inline script for the vendored libraries, so it does not stop
  injection on its own. Keep both when you edit `assets/board.html`.

## Check before you show it

- [ ] Every question in the board JSON is also in the chat message (the board is a mirror).
- [ ] Every card has a diagram or a wireframe, or a `tradeoff` table at minimum.
- [ ] The rendered page opens and no diagram shows `Syntax error`.
