# Objects and forms

Design rules to create, edit, display, and delete one business object. `frontend-forms` owns how
the form is built (react-hook-form, Zod, `handleApiFormError`). A row marked **HRIS** is a project
decision where the Fiori rule does not transfer. Binding rules: `docs/DESIGN.md` → DS-F04,
DS-O01–O06.

## Side panel or page

**HRIS** (user decision 2026-11-28, DS-F04): create and edit forms open in a side panel (`Sheet`, from the
right), not in a `Dialog`. A `Dialog` stays for decisions and confirmations (`ConfirmDialog`).

Check the wizard first (`floorplans.md`). For a form that is not a wizard, use a side panel only
when every line is true. Otherwise use an object page.

| Test | Side panel allowed when |
|---|---|
| Field count | 8 fields or fewer |
| Structure | One group, no section navigation |
| Line items | No table of line items or sub-objects |
| Context | The user stays on the page that opened it |
| Guidance | No ordered steps (that is a wizard) |

Exception to the line-items test (DS-F04, user decision 2026-11-30): a side panel may hold one fixed
list of quantity fields with no add or remove. Example (target module, not existing code): one day count per leave type in a leave balance adjustment.

- Never use a form panel for a plain message or a success confirmation.
- A side panel saves only on its save action. Closing it changes nothing; with changed data it asks first (DS-O05).
- A side panel has its finishing actions in its footer, right-aligned, with one primary. Never make "Batal" primary.
- A dialog form (a single-field quantity dialog, below) has one or two actions, right-aligned, with one primary.
  A filter dialog may also put "Reset Semua" on the far left (`actions-and-messages.md` → Action placement).
- Open a side panel full width on a phone. From `md`, make it about 480–640 px wide.
- A wizard panel may be wider.
- Let long content scroll inside the panel. Keep the header and the footer visible.
- Put the first focus on the first meaningful field.

### Single-field quantity dialogs

Use this pattern when users repeatedly enter a quantity and save a draft.

- Focus and select the prefilled quantity when a dialog opens for fast entry in one editable numeric field (L157).
- Use one form submit action for Enter from the quantity field and the primary save button.
- Show a short Enter hint beside the field.
- Reject blank input before number conversion. Accept an explicit zero when the business rule allows it.
- Show validation errors at the field. Prevent repeated submissions while the save is pending.

[SAP Fiori UI Element States](https://www.sap.com/design-system/fiori-design-web/v1-154/foundations/best-practices/ui-elements/ui-element-states) guides initial focus.
[SAP Fiori Dialog](https://www.sap.com/design-system/fiori-design-web/v1-154/ui-elements/dialog) guides the primary action.
[Fiori Form Field Validation](https://www.sap.com/design-system/fiori-design-web/v1-154/ui-elements/form-field-validation) describes Enter for validation in S/4HANA.
Enter to save from this field is an HRIS adaptation for fast draft entry.

## Form structure

- Order fields in the sequence the user thinks in. Group related fields under a title.
- A form with one group uses the form title only.
- Put labels above the fields.
- Use one column on a phone and in a side panel. Use up to 2 columns from `md` on a page and 3 from `lg`.
- Balance groups across columns to reduce scrolling.
- Do not hide groups behind collapsible panels. Reduce the number of fields.
- Keep the unit on the row of its field.
- Right-align numeric input. In display mode, show an empty value as "—".

## Labels and required fields

- Every control has a label. Two paired fields may share one label: "Jumlah / Satuan".
- A label is short and names the value. It is never help text.
- Mark a required field through the `required` prop of the `*Form` wrapper. Never type the asterisk.
- Show the required mark in edit and create mode only.
- A single checkbox carries its own text. A checkbox group has one label.

## Choose the input control

Start with the simplest control that fits.

| Need | Control |
|---|---|
| On or off for one setting or one object, applied at once | `Switch` |
| On or off across selected objects | `SelectForm` in a mass-edit side panel |
| On or off, saved with the form | `CheckboxForm` |
| One of up to 8 options that must stay visible | `RadioGroup` (`components/ui/radio-group.tsx`) |
| One of 2 to 12 options | `SelectForm` |
| One of 13 to about 200 options | Combobox: `Command` + `Popover` |
| One of more than about 200 options | Combobox with server search |
| An option the user may also create | `EnhancedCreatableCombobox` |
| Several of a set | `MultiSelectForm` |
| One date / a range / a month | `DatePickerForm` / `DateRangePickerFilter` / `MonthPicker` |
| Multi-line text | `TextareaForm` |

- Preselect the least risky option in a radio group. Add an explicit "none" option when valid.
- Show a first "(Belum dipilih)" entry in a select that may stay empty. Never a blank entry.
- Hide an option the user cannot choose. Set a default when one exists.
- Sort options in a logical order. Sort by name above 8 options.
- Set the minimum and maximum date from the business rule.
- Show a character counter on a text area with a limit.
- When several attributes identify an entry, show them in the option: code, name, and one more.

## Placeholder and helper text

See `ux-writing.md` → Placeholders and helper text. A placeholder is never the label.

## Read-only, disabled, hidden

| State | Use when |
|---|---|
| Hidden | The user can never use it: permission (`<Can>`), mode, or object state |
| Plain text | The value is never editable, also in edit mode |
| Read-only | The value matters now and must stay readable and focusable, but cannot change now |
| Disabled | It is obvious how to enable it, for example a checkbox beside it |

- When the reason is not obvious, keep the control enabled and explain on use.
- Never show a validation state on a read-only field or in display mode.
- Do not disable the save action because the form is invalid. Validate on submit.
  **HRIS:** disable it only while required data loads or the mutation is pending (FU04,
  `frontend-forms`).

## Validation

- Always validate the whole form on save or create. The backend is the authority (FF06).
- A short form may also validate a field on blur. A long form validates on submit only.
- Mark the failing field and show the message at the field. The message says how to fix it.
- Remove a message as soon as its problem is gone.
- An error blocks the save. A warning does not.
- Fields that belong together, such as amount and currency, show the same message.
- A long form with several errors also shows an `Alert` summary above the form.
- A message that belongs to no field goes to the page or dialog level
  (`actions-and-messages.md`).
- Keep the form busy during the save. Stay in edit mode when the save returns messages.

## Display, edit, create

- Open an object in display mode. The header "Ubah" action switches the page to edit mode.
- Keep one layout for all modes. Do not add a history entry when the mode changes.
- Hide edit-only actions in display mode.
- A new object page is titled "\<Objek\> Baru".
- After a save, show display mode and a success toast.
- For serial entry, return to the list after the save.
- When few sections are editable, edit a section in place. While it is open, replace its "Ubah"
  action with "Simpan" and "Batal".
- Use the same pattern to create and to edit one kind of item.

## Save and cancel

- Put the finishing action and "Batal" in the footer of the page or the dialog. Keep it visible.
- Order the actions left to right: "Batal", secondary, then the primary on the right.
- Label the finishing action of a create or copy form with the create verb of the object:
  "Tambah" or "Buat". Label it "Simpan" on an edit form (`ux-writing.md`, DS-W01).
- Use "Terapkan" for a line or sub-item when the parent form saves everything.
- Confirm success with a toast, not with a dialog. The one exception is a value the user must
  copy once (DS-M02).
- **HRIS:** the save button uses the `success` variant (`docs/DESIGN.md` → Form). It counts as the
  one primary action of its region.

## Unsaved changes

- A long page form or a side-panel form warns when "Batal" or in-app navigation would drop unsaved changes (DS-O05).
- Skip the warning when nothing changed.
- The navigation guard asks "Tinggalkan halaman tanpa menyimpan?" with `[Batal] [Tinggalkan]`,
  as in the `frontend-forms` recipe.
- The page "Batal" action on a changed form asks "Buang perubahan?" with `[Batal] [Buang]`.
- A side-panel form with changed data asks "Buang perubahan?" before it closes ("Batal", Esc, outside click, navigation). With no change it closes at once (DS-O05).
- A dialog form has no unsaved-changes guard. While a save outcome is uncertain, its close follows DS-M07.
- **HRIS:** no HRIS form has a page guard or a side-panel guard yet. The shared side-panel hook is
  `apps/web/src/hooks/use-panel-guard.ts` (user decision 2026-11-28). Build a page guard with the `useBlocker`
  recipe in `frontend-forms` → `references/server-errors-and-dialogs.md` §7.

## Delete

- Always confirm the delete of a saved object. Use `ConfirmDialog` (FF08).
- Name the object type and its code: "Hapus Kontrak KTR-0012?". For several objects, give the count only.
- Buttons are "Hapus" and "Batal". "Hapus" uses the `destructive` variant.
- Skip the confirmation only for an unsaved line in edit mode that is easy to add again.
- After the delete, show the updated list and a toast.
- Hide the delete action for a state that never allows it. Disable it when no selected row qualifies.
- The app has no undo for a delete. Do not promise one in the text.

## Copy and mass edit

- Allow a copy for one selected object. Open a prefilled create form. Finish with the create
  verb of the object.
- Offer mass edit only when the selected rows share editable fields. Open it in a side panel.
- Offer "Pertahankan Nilai" first in a mass-edit field. Preselect it when the affected values differ.
- Preselect the current value when all affected rows share it.
- Use a select with "Aktif" and "Nonaktif" for a boolean field.
- Show how many selected rows the change affects. Name any narrower scope, such as the active page.
- Enable "Simpan" after the user selects a different value. Apply the change when they save.
- Do not offer "Kosongkan" for a required field.
