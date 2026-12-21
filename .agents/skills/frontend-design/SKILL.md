---
name: frontend-design
description: 'UX design conventions for ERP screens in apps/web. They adapt the SAP Fiori design guidelines to the ERP stack (shadcn/ui, Tailwind 4, Poppins, the operational blue tokens). The skill chooses the floorplan of a screen (list report, worklist, object page, wizard, overview page, initial page). It decides side panel versus page for create and edit. It places actions and sets button emphasis. It picks the message channel (toast, field, Alert, dialog). It defines the empty, loading, and busy states, and sets the Indonesian UI wording. Use it before frontend-ui for new screens and layout or flow changes. Use it for edits to filters, table toolbars, row actions, wording, or UI states. Use it for ui.md and wireframes. Use it when the user asks for "desain halaman", "pola Fiori", "list report", or "object page". Use it for "dialog atau halaman", "panel samping atau halaman", "urutan toolbar", or "aksi per baris". Use it for "split button", "konfirmasi hapus", or "empty state". Frontend only; it never changes apps/api or packages/shared.'
---

# Frontend — Screen Design Conventions

This skill decides **which pattern** a screen uses. `frontend-ui` decides **how to build it** with
components and tokens. Load this skill first, then `frontend-ui`.

The conventions come from the SAP Fiori for Web design guidelines (v1.154), rewritten for this
stack. Apply the ERP rules in this skill for implementation.

**Authority.** `docs/DESIGN.md` holds the binding rules (`DS-xxx`); `docs/design.rules.json` is
their machine-readable form. This skill explains how to apply them. When the two differ,
`DESIGN.md` is right; fix this skill in the same change.

**Scope.** Frontend design only. Business rules stay in the backend (FA01). The rules apply to
new screens and to screens a change touches. An old screen that differs goes to
`docs/DESIGN.md` → Known Deviations; fix it when its file is touched.

## What stays ERP

Fiori gives the patterns. The ERP keeps its identity. Never change these to match Fiori:

- Poppins is the only font (DS-T01). The operational blue palette stays (DS-C01–C07).
- shadcn/ui primitives in `src/components/ui/` are the only component layer (DS-N01–N05).
- No SAPUI5, UI5 Web Components, SAP icons, or SAP theme files.
- Light theme only. Full-width, mobile-first pages (DS-L01, DS-L02).
- UI text is Indonesian (FU08).

A reference row marked **ERP** is a project decision that replaces the Fiori rule. Follow it.

## Design a screen — steps

Do these in order. State each decision in one line in the module `ui.md` or the plan.

1. **Name the task.** One sentence: who does what to which business object, and how often.
2. **Choose the floorplan** (`references/floorplans.md`). One floorplan per screen (DS-F01).
3. **Create or edit: side panel or page?** Use the side-panel test in `references/object-and-form.md`
   (DS-F04).
4. **Lay out the regions** around the facts the user needs for the next decision. Follow the selected floorplan. For a list, ask the loading mode
   (`AGENTS.md` → Open decisions).
5. **Place the actions** and choose at most one primary action (DS-B01–B05).
   For list filters, toolbars, and row actions, read `references/list-and-table.md`.
   For page actions and emphasis, read `references/actions-and-messages.md`.
6. **Define the states:** the empty cases, loading, error, busy, and the confirmations
   (DS-M01–M07). For an existing screen, grep `docs/DESIGN.md` → Known Deviations for its file;
   plan the listed adoption (L456).
7. **Write the UI text** with `references/ux-writing.md` (DS-W01–W05).
8. **Map each part to an ERP block** (`references/component-map.md`). A missing block follows
   DS-N04.
9. **Record it.** Write the screen in `docs/modules/<module>/ui.md` with a `wireframe` block
   (`module-documentation`). Render options with `design-board` when the user must compare.
10. **Build** with `frontend-ui`, `frontend-forms`, and `frontend-route`.

A Fast-tier change skips step 9. It still follows steps 2 to 8 for the part it touches and
states the decisions in its change report (DS-F01).

## Binding rules

The binding rules are `docs/DESIGN.md` → Screen Patterns (DS-F, DS-G, DS-O, DS-B, DS-M, DS-W).
Read the section for the step you are on. The reference files below hold the detail and the
examples. Choose the floorplan with the decision table in `references/floorplans.md`.

## Visual alignment

`references/visual-alignment.md` separates three groups:

- **Kept:** font, palette, components, radius, theme.
- **Binding now:** the semantic state map (DS-C08), elevation by container (DS-E04), and the
  breakpoint map (DS-L07).
- **Target, not binding:** compact density, the 12 px minimum text size, and a `neutral` token.
  A `feature/` branch makes these binding together with the code change. Until then, follow the
  current `docs/DESIGN.md` values. Do not apply a target in a feature file.

## Change a rule

1. Before you write a new rule, grep its topic (not only an id) in `.agents/skills/`,
   `docs/DESIGN.md`, and `frontend-dev-flow/references/rules.md`. Align with the rule that
   exists, or change both in the same commit (L126).
2. Change `docs/DESIGN.md` and `docs/design.rules.json` together (`DESIGN.md` → Change Process).
3. Grep the rule id and its key phrase repo-wide. Change every hit in the same commit (L005).
4. Update this skill and `frontend-ui` when the rule text they carry changes.
5. A rule is `gated` only when a test or a check enforces it. Do not claim more.

## Checklist

- [ ] The screen names one floorplan; regions follow its order (DS-F01–F03). On a list screen change, check every region: one control height, one segmented style (L398).
- [ ] Create and edit use a side panel or a page by the side-panel test (DS-F04).
- [ ] At most one primary action per page and per dialog; finishing actions in the footer
      (DS-B01, DS-B02).
- [ ] The active list uses one toolbar for row-selection actions, column settings, and export (DS-B02, DS-B04).
- [ ] Trash shows only actions for deleted records. Follow [Trash views](references/list-and-table.md#trash-views) (DS-B06).
- [ ] Identifier as the first data column and alignment by data type (DS-G02, DS-G03).
- [ ] Row actions follow DS-G04. Put the main action first in the menu. Separate destructive actions at the bottom.
- [ ] Empty, loading, error, and busy states are defined for every data region (DS-G06, DS-M04, FU04).
- [ ] The message channel fits the situation; confirmations only where data is lost; a lost answer shows the
      uncertain outcome (DS-M01–M03, DS-M07).
- [ ] Required marks from the wrapper; controls chosen by option count (DS-O01, DS-O02).
- [ ] UI text uses the standard action labels and message patterns (DS-W01–W05).
- [ ] Every part maps to an ERP block; no UI5 control and no new UI kit (DS-N04).
- [ ] No visual target applied in a feature file.
- [ ] The decisions are recorded in `ui.md` or the plan; a Fast-tier change states them in its
      change report.

## References

| File | Read when |
|---|---|
| `references/floorplans.md` | Choosing the page type; laying out a list, object page, wizard, or dashboard |
| [references/dashboard.md](references/dashboard.md) | Choosing metrics, card order, or drill-down destinations for a dashboard or module wireframe |
| `references/list-and-table.md` | Designing or changing filters, tabs, table toolbars, row actions, selection, export, columns, or empty states |
| `references/object-and-form.md` | Deciding side panel or page; form structure; control choice; validation; save, cancel, delete |
| `references/actions-and-messages.md` | Placing actions; button emphasis; choosing a message channel; busy states; confirmations |
| `references/ux-writing.md` | Writing any Indonesian UI text: labels, buttons, titles, messages, empty states |
| `references/visual-alignment.md` | Mapping a Fiori visual concept to ERP tokens; checking what is binding and what is a target |
| `references/component-map.md` | A design names a Fiori concept and you need the ERP building block |
