# Actions, messages, and states

Where an action goes, how strong it looks, and how the app talks back. A row marked **HRIS** is a
project decision where the Fiori rule does not transfer. Binding rules: `docs/DESIGN.md` →
DS-B01–B05, DS-M01–M07.

## Action placement

Put each action next to the content it changes.

| Action | Place | Example |
|---|---|---|
| Changes the whole page or object, does not finish the task | Page header, right side | "Ubah", "Hapus", "Cetak" |
| Finishes the task | Footer of the page or dialog | "Simpan", "Tambah", "Batal" |
| Works on the table or the selected rows | Table toolbar | "Tambah Baris", "Hapus (3)" |
| Works on one row | Last column of the row | "Ubah", row menu |
| Navigation back or up | Left side of the header | Back link |

- Order header actions: business actions first, then edit and delete, then generic ones (print,
  export).
- In a horizontal footer, put the negative path (default label "Batal") on the left. Put the forward path on the right.
- This order is the default for confirm and form dialogs.
- A dialog that allows a third action puts the optional alternative path between them. A form dialog has one or two actions (`object-and-form.md`).
- Lay out the footer with `DialogFooter`. `ConfirmDialog` is the example of a confirmation with two buttons.
- Exception: a filter dialog puts its reset button ("Reset Semua") on the far left.
- By default, `DialogFooter` stacks the actions on a narrow screen, with the forward path on top.
- Keep a shared action in the same position on every page.
- Use a link to navigate and a button to act.
- A link inside one table does one thing: it navigates, or it opens a popover. Not both.

## Emphasis

| Role | `Button` variant |
|---|---|
| The primary action of the page or dialog (at most one) | `default`; **HRIS:** `success` for the save action |
| Secondary action at page level | `outline` |
| Secondary action in a table toolbar or a row | `ghost` or `outline` |
| Negative path: "Batal", "Tutup" | `outline` or `ghost`, never primary |
| Destroys data: "Hapus" | `destructive`, always behind `ConfirmDialog` |
| Decision pair: "Setujui" / "Tolak" | `success` / `destructive`, with no other primary beside them |

- Show at most one primary action per page, counted across header and footer. A user without
  the permission sees none (`<Can>`).
- A dialog has at most one primary action.
- Use a semantic variant (`success`, `destructive`, `warning`) for its meaning only. Never use
  one for decoration.
- A table's main action is not primary when the page already has a primary action.
- Do not use the legacy `teal` and `rose` variants (`docs/DESIGN.md` → Form).

## Overflow and icon-only actions

- When space runs out, move secondary actions from the right into a menu named "Lainnya".
- Use a `DropdownMenu` for simple actions. Use a popover when the group contains compound controls.
- Every action in the menu has a text label, also when its button was icon-only.
- Use an icon-only button only for an action every user knows: search, close, more, print.
- Every icon-only button has an `aria-label` and a `Tooltip` (DS-A03).
- Group related actions under one menu button.
- Never put critical information in a tooltip. Tooltips go on interactive elements only.
- A help tooltip describes the changed case only. It says that every other case keeps its existing rule (L375).

## Split menu buttons

- Use `SplitMenuButton` when users can run a default action directly and open related options.
- Name the default action on the left. Put a labeled menu trigger on the right.
- Use one border around both areas and one divider between them.
- Let the default action fill the available width. Keep the trigger width fixed.
- Align the dividers and right edges when the controls stack in a menu.
- Keep column options available when an empty selection disables the default action.
- Give a stretched split menu button a flexible action area and a fixed-width trigger; use `SplitMenuButton` (L128).

## Which message goes where

First check whether a better design removes the need for the message.

| Situation | Channel | HRIS component |
|---|---|---|
| An action finished and needs no reply | Toast | `notificationAtom` |
| A field value is wrong | At the field | `*Form` wrapper error, `handleApiFormError` |
| Several fields are wrong in a long form | At the fields, plus a summary above the form | `Alert` |
| Status of a page or a section | Inline strip near the content; a save status goes inside the section the user saved from, not the page top (L553) | `Alert` |
| The user must decide or acknowledge | Dialog | `ConfirmDialog`, `DialogAlert` |
| A bulk action finished with mixed results | Dialog with the failed rows and their reasons | `Dialog` |
| A route cannot load | Route error | `RouteError` |
| A save got no readable answer (uncertain outcome) | Warning strip at the top of the dialog body; the footer primary becomes "Kirim Ulang" | `Alert` (warning), DS-M07 |
| A save is confirmed, its refresh failed | Success toast, then a warning strip on the screen that stays | `notificationAtom` + `Alert` (warning), DS-M07 |

- A toast is for short success feedback. Never use it for a warning or a decision.
- **HRIS:** an error that belongs to no field and needs no decision may use the `errorAtom` toast,
  the existing mechanism. An error the user must fix on the form goes to the field or the `Alert`.
- Never use a dialog to confirm success. The one exception: a dialog that shows a value the
  user must copy once, such as a new API key (DS-M02).
- Do not put a strip inside a table cell. Do not use a strip for a field error.
- Show one strip per page or section. Do not stack strips.
- A strip that states a lasting status has no close action. A dismissible strip has one.
- A message dialog has two buttons at most: the action and the negative path.
- Close an error dialog with "Tutup".
- Write every message with the patterns in `ux-writing.md` → Messages.

## Severity

| Severity | Meaning | Token |
|---|---|---|
| Error | Processing is blocked. The user must fix it | `destructive` |
| Warning | The user may continue, but a problem may follow | `warning` |
| Success | The action finished without a problem | `success` |
| Information | Non-critical, non-blocking guidance | `info` |
| Neutral | No semantic meaning. The default | `muted` pair |

- A form field has one validation state at a time (DS-M06).
- A field goes back to neutral after a valid entry. Do not mark it green.
- Never show a validation state on a read-only field or in display mode.
- A business status and a page message keep their semantic color in every mode.

## Confirmation

- Confirm before an action that destroys saved data or cannot be undone.
- Confirm before a long page form loses unsaved changes (`object-and-form.md`).
- Do not confirm a routine, reversible action. A needless dialog trains users to click through.
- Do not confirm the removal of an unsaved line that is easy to add again.
- The dialog asks the action as a question. The action button repeats the verb
  (`ux-writing.md`).
- After a confirmed delete, show a toast.

## Busy and loading

- Scope the busy state to the smallest region that waits. Keep the rest of the page usable.
- Never block the whole app shell for a page load.
- Use a skeleton for the first load of a page or a table: `Skeleton`, `TableSkeleton`.
- Show one busy state per region. Several spinners in one region become one on their container.
- While a mutation runs, disable its button and show the wait text: "Menyimpan..." (FU04).
- An operation that can run longer than 10 seconds shows progress and a way to leave.
  **HRIS:** run it in a worker and poll its status (`import-pipeline`, `backend-jobs`).
- Use `Progress` for a measured amount. Always give it a label.

## Interaction states

- Every interactive element has a visible focus state (DS-A02).
- Never put essential information behind hover only. Touch has no hover.
- A parent checkbox shows the mixed state when only some children are selected.
- For hidden, read-only, and disabled, see `object-and-form.md`.

## Semantic color

- Use a semantic color only for its meaning (DS-C08).
- Never show a status by color alone. Add text; add an icon only when it is clear (DS-A05).
- Prefer a text status. A neutral status has no icon.
- Avoid `info` for a lifecycle status. It is the brand blue and reads as a link or an action.
- A status the domain defines (for example a leave request status) keeps one color in every screen. Define it
  in the feature `labels.ts` (FU07).
