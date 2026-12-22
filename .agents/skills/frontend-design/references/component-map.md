# Component map — Fiori concept to HRIS building block

Use this map when a design, a ticket, or a user names a Fiori concept. Build the HRIS block, never
a UI5 control (DS-N04). Paths are under `apps/web/src/`. `frontend-ui` →
`references/components.md` shows how to use each block.

## Page and layout

| Fiori concept | HRIS building block | Note |
|---|---|---|
| Shell bar, side navigation | `Sidebar` + `Topbar` (`components/layout/`, `sidebar.config.ts`) | DS-L06 orders the groups |
| Launchpad home | The dashboard route | No tiles |
| Dynamic page title | Page header: `h1`, description, actions; `usePageTitle` | `docs/DESIGN.md` → "List header with category and status tabs" |
| Collapsible header content | Key facts block below the title | No collapse behavior is built |
| Breadcrumbs | Back link in the header | `breadcrumb` is not installed: DS-N04 |
| Footer toolbar | `DialogFooter`; a sticky footer bar on an object page | No shared page footer yet: compose one in `components/` on second use |
| Flexible column layout | Navigate to the object page, or `Sheet` for a side look | No multi-column layout |
| Anchor bar, icon tab bar | `Tabs` | Keep the active tab in the URL |
| Section, subsection | `Card` with a title | One form or one table per subsection |
| Wizard | `Stepper` (`components/ui/stepper.tsx`) | See `import-pipeline` for an existing flow |
| Overview page card | `Card`, `InfoCard`, `InfoTile` | |

## Lists and tables

| Fiori concept | HRIS building block | Note |
|---|---|---|
| Filter bar | Filter row: `Input`, `SelectFilter`, `DateRangePickerFilter` | `docs/DESIGN.md` → Layout |
| Search field | `Input` with `useDebouncedUrlInput` (`shared/hooks.ts`) | |
| Variant management | None | Use URL state and tabs; do not build saved views |
| Responsive table, grid table | `DataTable` (`components/ui/table/data.tsx`) | Small static table: `Table*` |
| Table toolbar | `ListReportToolbar` | Use `DataTable` `renderToolbar` for column settings. Supply the feature actions, the direct CSV and Print PDF buttons, and the selection menu items (DS-B02). |
| Table personalization | `DataTable` column settings and pinning | |
| View settings (sort) | `SortableHeader` | The API sorts (FU06) |
| Growing list, "More" | "Muat lagi" footer of the `infinite` mode | Mode is asked per screen |
| Object status | `StatusPill` + `<feature>.labels.ts` | FU07 |
| Object identifier, object number | Bold first cell; `font-mono tabular-nums` for numbers | DS-T02 |
| Row action | Icon `Button` or `DropdownMenu` in the last column | FU09 `meta.label` |
| Illustrated message | Headline, description, and an action in the table body or the page | No illustration set |
| Export to spreadsheet | CSV export (`export-csv`) | |

## Forms and input

| Fiori concept | HRIS building block | Note |
|---|---|---|
| Form, form group | `Form` (`components/ui/form/main.tsx`) + titled groups | `frontend-forms` |
| Label | Rendered by the `*Form` wrappers; `Label` for a raw input | |
| Input field | `InputForm`, `InputGroup` | |
| Text area | `TextareaForm` | |
| Select | `SelectForm`; filter: `SelectFilter` | |
| Combo box | `Command` + `Popover` | |
| Multi-combo box, multi-input | `MultiSelectForm` | |
| Value help dialog | Combobox with server search; `EnhancedCreatableCombobox` when the user may create | No table-style help dialog |
| Radio button | `RadioGroup` | `components/ui/radio-group.tsx` |
| Checkbox / switch | `CheckboxForm` / `Switch` | |
| Date picker, date range | `DatePickerForm`, `DateRangePickerFilter`, `MonthPicker`, `MonthRangePicker` | |
| Step input, slider | `InputForm` (number) / `SliderForm`, `RangeSliderForm` | |
| File uploader | Hidden file input + `Button` (DS-N03) | `file-upload` |
| Display field (label and value) | `InfoField` | |
| Draft handling | None | No server draft; see unsaved changes in `object-and-form.md` |

## Actions and messages

| Fiori concept | HRIS building block | Note |
|---|---|---|
| Button types | `Button` variants | `actions-and-messages.md` → Emphasis |
| Menu button, overflow | `DropdownMenu` | |
| Split menu button | `SplitMenuButton` | Use for a default action and related options. |
| Link | Router `Link`, or `Button variant="link"` for an action | |
| Dialog | `Dialog` | |
| Mass edit of Others | `BulkOthersDialog` | Supply the feature form schema and the editable rows on the active page. |
| Message box (confirm) | `ConfirmDialog` (`components/ui/dialog/dialog.confirm.tsx`) | FF08 |
| Message box (inform, error) | `DialogAlert` (`components/ui/dialog/dialog.alert.tsx`) | |
| Message toast | sonner through `notificationAtom` / `errorAtom` | Features do not call `toast` directly |
| Message strip | `Alert` | |
| Message popover, message view | Field errors + an `Alert` summary | No message list component |
| Popover, quick view | `Popover` | |
| Tooltip | `Tooltip` | Never the `title` attribute (L010) |
| Busy indicator | `Skeleton`, `TableSkeleton`, pending button label | |
| Progress indicator | `Progress` | |
| Icon | `lucide-react` | |
| Avatar | `Avatar` | |

## When no block exists

Follow DS-N04 in order: the component list, the shadcn registry, then a composition of existing
primitives in `components/ui/`. Never add a UI kit. Never build a shared block inside a feature.
