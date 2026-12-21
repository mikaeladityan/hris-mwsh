# Lists, filters, and tables

Design rules for a list report or a worklist (`floorplans.md`). `frontend-ui` →
`references/data-table.md` owns how `DataTable` is built. A row marked **HRIS** is a project
decision where the Fiori rule does not transfer. Binding rules: `docs/DESIGN.md` → DS-G01–G06.

## Filter row

- Order the row: search, then filters, then the reset action.
- Show by default only the filters that are required, used often, or reduce the list strongly.
- Preset a value that makes sense, most of all for a required filter and a date range.
- Use the simplest control that fits. Use a date range picker for a time filter.
- Apply a filter change at once. Do not add an "apply" button to a normal list.
- **HRIS:** a list with many filters may group them in a filter dialog behind one "Filter" button
  with the active count. The dialog applies its draft on "Terapkan"; the search box stays live
  in the row (DS-G01). No HRIS list uses a filter dialog yet; `features/activity-log/components/filter-bar.tsx` is a filter row.
- Clear the row selection when the search, a filter, or the sort changes.
- Do not repeat a filter in the table toolbar when the filter row has it.
- Remove a filter from the row when a tab or a view switch already applies it.
- **HRIS:** the reset action shows only while a filter is active (`docs/DESIGN.md` → Layout).
- **HRIS:** filter state lives in the URL and goes to the API (FD04, FU06). Only the `paged`
  mode keeps `page` and `take` there.

## Search

- Search live with a debounce. **HRIS:** use `useDebouncedUrlInput` (`@/shared/hooks`).
- Match "contains" and ignore case. The API owns the match (FU06).
- Search across the columns the user sees as the identity of the row, not one column only.
- Keep the current sort when results arrive.
- Give the field a clear action. Use a placeholder in place of a label: "Cari nama atau email".

## Views and tabs

- Use `Tabs` for predefined views of one dataset: lifecycle status or category.
- Use a compact switch for 2 or 3 views. Use a select above 3 views.
- Use text-only tabs. Show the count in parentheses after the label: "Menunggu (4)".
- Never show a tab row with one tab.
- Keep the active tab in the URL.

## Table toolbar and title

Use one toolbar immediately above the column headings (DS-B02, DS-B04).
Follow [Trash views](#trash-views) for deleted records (DS-B06).

- Put the title and counts on the left. Omit a repeated title when the surrounding area names the table.
- Put the result count in parentheses, such as "User (374)". Omit the count at zero.
- Count every row the user can reach across pages. Show the selected count separately, such as "12 terpilih".
- Put the clear-selection control beside the selected count. Give an icon-only control a tooltip and an accessible name.
- Put actions for selected rows next to the selected count.
- Put active-list tools on the right. Order reload, column settings, export, and overflow.
- Place a business action that operates on the table results before these tools.
- Separate permanent cleanup with a divider when it shares the toolbar with other actions.
- Keep active-list column settings in the toolbar. Reuse the `DataTable` control.
- When space runs out, move secondary actions from the right into a menu named "Lainnya".
- Keep available main, create, add, and delete actions visible. Use a neutral variant if the page already has a primary action.
- **HRIS:** A selection-dependent action may appear when the user selects rows. Keep it in the same toolbar.
- **HRIS:** show "CSV" and "Print PDF" as direct buttons for all filtered rows (DS-B02).
- **HRIS:** with selected rows, the same buttons read "CSV (<n>)" and "Print PDF (<n>)" and report only the
  selected rows. Put the bulk actions in one selection menu "Aksi" beside the count. Put other data
  actions (import, sync) in "Lainnya".

## Trash views

Follow `docs/DESIGN.md` → DS-B06; it lists every Trash rule. HRIS details:
- Its "view navigation" includes navigation back to the active list.
- Use "Pilih aksi" when a row offers multiple actions.
- Use a direct button when a row offers one action.

## Row actions and navigation

| Action scope | Place |
|---|---|
| The whole table or the selected rows | Table toolbar |
| One row, or depends on the row state | Last column, in a `DropdownMenu` or as icon buttons |
| One cell | Inside the cell |

- Keep the action column last. Give it an accessible name. Use `meta.label` for a renderer header (FU09).
- Default to one `DropdownMenu` when a list report has multiple actions per row (DS-G04).
- Use an ellipsis for the trigger. Use the tooltip "Pilih aksi" and include the row identifier in its accessible name.
- Put the main action first. Example (target module `master/leave-type`, not existing code): "Edit Jenis Cuti", then "Ubah Status".
- Use a direct button when the view offers one row action or the task needs one-click access.
- Show at most two action buttons per row. Put any remaining actions in the menu.
- Keep the menu when permissions limit its items.
- Use a labeled edit icon when the action enters edit mode in the row.
- When the row has an object page, keep its identifier link or navigation indicator visible.
- Keep row controls independent from row navigation.
- Put a destructive action at the bottom. Use a separator when the menu has other actions.
- Use the destructive menu variant and `ConfirmDialog` for a row delete.
- Close the menu before opening its dialog. On close, return focus to the trigger for the same row.
- Resolve that trigger by stable row identity if the table can replace its DOM element.
- Hide a row action the user cannot use for that row. Do not show it disabled.
- Show a new record first in the list until the next refresh, when the sort allows it.

## Selection and bulk actions

- Put the checkbox column first, before the identifier. `DataTable` owns its position.
- Never disable a row checkbox. Report unsuitable rows after the action starts.
- Disable a bulk action when no selected row qualifies. Enable it when one row or more qualifies.
- Before a partial run, warn with the numbers: "2 dari 5 pengajuan cuti tidak dapat diproses. Proses sisanya?".
- Full success shows a toast. A partial result shows the failed rows with their reason.
- Keep the rows that still exist selected after the action.
- Open a mass-edit side panel to change a shared attribute across selected rows (`object-and-form.md`).
- Show the affected count before the user saves. Name the scope when it covers fewer rows than the selection.
- Show the count on the action: "Hapus (3)".

## Columns

- Make the identifier the first data column, in bold, after the selection column when the
  table has one. Never hide it and never let the user hide it.
- Show a secondary code below the name or in parentheses after it.
- Left-align text, codes, and status. Right-align numbers and amounts (DS-T02).
- Center icons and avatars. Align the header like its cells.
- Keep the unit beside its number. Move it to the header only when every row has the same unit.
- Emphasize only the key number of the row.
- Show status as a `StatusPill` with text. Never use color alone (DS-A05).
- Show one row state below the identifier at a time: for example "Draf" or "Terkunci".
- Plan about 8 columns at full width, 3 to 5 in a narrow panel, and 1 or 2 on a phone.
- On a small screen, keep the identifier and the key attribute. Drop low-priority columns first.
- **HRIS:** an empty cell shows "—" (`ux-writing.md`).

## Sort and column settings

- A table with about 20 rows or fewer needs no sort, filter, or group control.
- Set a meaningful initial sort. Offer both directions.
- Sort status by severity, not by its label text.
- Offer column settings when most users need more than about 5 columns. Use the `DataTable`
  column settings; do not build a second dialog.
- Never combine manual row reordering with sorting.
- Do not use grouping to show a hierarchy.

## Loading more data

- **HRIS:** the list loading mode (`paged`, `infinite`, `infinite-virtual`) is an open decision.
  Ask the user per screen and record it in `ui.md` (`AGENTS.md` → Open decisions).
- With "Muat lagi", show the loaded and the total count near the button.
- Keep virtualized rows on one line and truncate. Variable-height rows may wrap.

## Empty and loading states

A table has four distinct empty cases. Each needs its own text (`ux-writing.md` → Empty states).

| Case | Show |
|---|---|
| No object exists yet | What appears here, and the create action when the user may create |
| Search or filters return nothing | That nothing matched, and a hint to change the search or filters |
| The load failed | What failed, and a retry action |
| The user must set a filter first | Which filter to set |

- Offer the next step as a secondary button or a link, not as a second primary action.
- Show loading in the table region only. Keep the header and filters usable.
- Use `TableSkeleton` for the first load. Show one loading state per region, not several spinners.

## Wrapping and truncation

- Wrap text the user must read. Truncate only secondary text.
- Make truncated text reachable in one step, also by keyboard: `Tooltip` or the detail view (L010).
- Never wrap or truncate a number with its unit.
- Size a column so that a typical value and the header fit.

## Export

- Export the visible columns in the same order, with the same filter and sort (`export-csv`).
  **HRIS:** a CSV that must import again also keeps its required import columns. No column picker.
- Use `SplitMenuButton` when a report can run directly and also offers a column picker.
- **HRIS:** a CSV export keeps tokens and raw numbers, so the file can be imported again
  (`export-csv`). Display text belongs in a print report (`print-report`).
- Place export last in its action group.
- Run a large export in a worker and show progress (`export-csv`, `backend-jobs`).
