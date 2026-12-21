# Floorplans — choose the page type

A floorplan is the page type of a screen. It fixes the regions of the page and their order. Choose
it before any component work. Binding rules: `docs/DESIGN.md` → DS-F01–F06.

## Decision

Ask these questions in order. Stop at the first "yes".

| # | Question | Floorplan |
|---|---|---|
| 1 | Is the task long or unfamiliar, with 3 to 8 ordered steps (a create, an edit, or a process such as import)? | Wizard |
| 2 | Does the task begin by entering or scanning the unique code of one known object? | Initial page |
| 3 | Does the user open one object from a list or direct link, edit it, or create one directly? | Object page (or a side panel, see `object-and-form.md`) |
| 4 | Does the user process a small, predefined queue of work items? | Worklist |
| 5 | Does the user find objects in a large set and act on them? | List report |
| 6 | Does the user need a role-based entry with content from several modules? | Overview page |

An analytical list page (chart and table linked, drilldown, KPI impact) is out of scope for v1.
Use a list report when drilldown is rare. Ask the user before you design one.

Choose from the task at entry. A screen title such as “Persetujuan Cuti” can describe either a search page or a queue.
The [SAP floorplan guide](https://learning.sap.com/courses/ui-development-with-sap-fiori/working-with-sap-fiori-design-guidelines_ab11c169-54de-4f51-87b9-f61c8a5198be) explains the underlying patterns.

## List report

Use it to find and act on objects in a large set. Most HRIS list screens are list reports.

Regions, top to bottom:

```text
Title + description                    [primary action, optional]
Category / status tabs (optional)
Filter row: search + filters            [reset]
Table toolbar: title and counts          [selected actions] [columns] [export] [more]
Table: column headings, rows, paging
```

- The title is the plural business object. Keep the title and primary action visible during scroll.
- Let the header scroll with the list when the screen design calls for it (DS-F06).
- A list report has at most one primary action: the create action, when the user may create
  (`<Can>`). Place it beside the title, not in the filter row.
- Apply a filter change at once. Keep search, filters, tab, and sort in the URL. The `paged`
  mode also keeps `page` and `take` there (FD04, FU06).
- Choose filters from how users locate records. For leave approvals, users can search by employee name or request number and narrow by leave type.
- In a wireframe, show the identifier and the facts that distinguish similar results on a phone.
- Use tabs for predefined views such as lifecycle status. Show a count per tab when the API gives it.
- Remove a filter from the filter row when a tab already applies it.
- Show the reset action only while a filter is active.
- A row click or the row title opens the object page.
- After an edit, remove a row that no longer matches the filter. Do not leave a stale row.
- Create in a side panel when the object passes the side-panel test in `object-and-form.md`.
- HRIS pattern: `docs/DESIGN.md` → "List header with category and status tabs" and "Filter row".

## Worklist

Use it when the user processes a predefined set of work items one by one. Examples: leave
requests to approve, contracts to renew.

Regions, top to bottom:

```text
Title + description                              [primary action, optional]
Status tabs with counts (optional)
Table: toolbar, header, rows
```

- A worklist has no filter row. If the user needs several filters, the screen is a list report.
- Tabs are categories over one dataset: "Semua", "Menunggu", "Selesai". Show the count on each tab.
- Show the evidence needed to choose the next item. Use due dates or priority only when the workflow supplies them.
- For approval, show the amount or quantity under review with its currency or unit. Group mixed currencies separately when showing totals.
- After the user processes an item, return to the list. Remove the item or move it to its tab.
  Confirm with a toast.
- Keep the list small. A long worklist needs filters, so it becomes a list report.

## Object page

Use it to display, create, or edit one object with several sections. No HRIS screen uses an
object page yet. A target example is the employee detail page `/employee/$slug`.

Regions, top to bottom:

```text
Back link or breadcrumb
Title (name or code) + status              [actions, one primary]
Key facts (label and value pairs)
Section navigation (anchors or tabs)
Sections → subsections → form or table
Footer bar: finishing action + Batal (edit and create only)
  edit → Simpan · create → Tambah or Buat
```

Header:

- The title is the object name or code. Add the type when it is unclear: "Kontrak: KTR-0012".
- A new object shows "\<Objek\> Baru" until it has a name.
- Show the status as a pill beside the title.
- Lead with the fact that determines the next decision. For leave review, show the requested days and the remaining balance before supporting details.
- Keep key facts essential. Show at most 5 label and value pairs per group.
- Use text buttons for business actions. Put the most important action first. One primary at most.
- Show at most one page-level message strip, between the title and the key facts.

Navigation and sections:

- Add section navigation when the page has more than two sections.
- Use tabs when a section holds complex content, such as a long table. Otherwise use anchors.
- Keep the navigation visible while the page scrolls.
- Put one form or one table in a subsection. Do not repeat the section title in its subsection.
- A table inside a section shows up to 20 rows directly. Above that, show 10 rows and a
  "Lihat Semua (n)" action, or move the table to its own tab.
- Edit a sub-object with fewer than 8 fields inline or in a side panel.

Modes:

- Keep one layout for display, edit, and create. Only the fields change from text to inputs.
- In edit mode, move the focus to the first empty required field.
- In display mode, allow a direct edit only for a small, non-critical change.

Footer:

- In edit and create mode, the footer always shows the finishing action and "Batal". Keep it
  visible. The finishing action is "Simpan" on an edit, and the create verb on a new object.
- Name a combined action in full: "Simpan dan Ajukan".
- In display mode, use the footer only for a review-then-decide action such as "Setujui" / "Tolak".
  Do not add a primary button beside that pair.

## Wizard

Use it for a long or unfamiliar create or edit task. HRIS primitive: `Stepper`
(`apps/web/src/components/ui/stepper.tsx`). The import flow (`import-pipeline`) is a wizard.

- Keep the flow between 3 and 8 steps. Use one form for 2 steps. Split a task above 8 steps.
- Do not use a wizard for a daily routine task. Use a form.
- Keep one title across all steps: "\<Objek\> Baru" or the process name.
- Validate the fields of a step before the user leaves it. Validate everything again on submit.
- End with a read-only summary. Give each summary section an edit action. Submit only there.
- Show every form value that changes a total or payable in that summary (L195).
- Label the last step button "Tinjau". Label the submit button with the real action.
- Keep valid entries when users revisit a step. On return to review, show the effects of their edits on dependent values.
- Mark a skippable step "(Opsional)".
- Warn before a change in an early step deletes the data of later steps.
- Confirm "Batal" with "Buang \<objek\> ini?" when the user entered data.
- Show a busy state when a step loads for more than 1 second.
- Run a wizard in a side panel when it belongs to the list that opened it; a stand-alone wizard is a page.

## Overview page

Use it as a role-based entry that combines content from several modules. The dashboard is the
HRIS overview page.

- Use it only with 3 or more cards from 2 or more modules. Otherwise use the module's list page.
- For metric scope and navigation, use [Dashboard cards and KPI summaries](dashboard.md).
- Order the cards by importance for the role. Mix card types: KPI, list, chart.
- Keep cards read-only. A card may offer a quick action and a link to its list.
- Keep a card title on one line, two at most.
- Hide a card the user has no permission for (`<Can>`); the backend stays the authority (FS01).

## Initial page

Use it when the user opens exactly one known object by its code or a scan.

- Show one input with search help in place of a list. Focus it on load.
- Render the found object below the input. Keep the input visible.
- Offer manual entry when the scanner is unavailable. For repeated scans, return focus to the identifier after completing the current item.
- Show a message when nothing matches. Keep the attempted code available for correction. Clear the previous result and its actions.
- If the search can return several objects, use a list report.

## Page layout rules

- Every page has one `h1`. The topbar title comes from `usePageTitle` (`frontend-ui`).
- Keep the title, the status, and the page actions visible. Only secondary header content may collapse.
- Put page actions that do not finish the task at the top right.
- Put finishing actions (save, cancel, submit) in the footer of the page or the dialog.
- Use the full width for data-dense pages (DS-L01).
- Use a side panel (`Sheet`) for a list-to-detail look and for the create and edit forms of DS-F04. Never split one object across panels.
- Never show an empty detail panel. Mark the row whose detail is open.

## Not transferred from Fiori

These exist only in the SAP stack. Do not build them without an approved design:

- Saved views (variant management) and page variants.
- Draft handling by the server.
- Launchpad tiles, shell bar, and intent-based navigation.
- The three-column master-detail layout.
- Multi-instance tabs for several open objects.
