---
name: frontend-forms
description: 'Forms in apps/web (TanStack Start) with react-hook-form 7 + zodResolver + Zod 4: the shared @hris/shared request schema, or a FE .extend() of it with a typed converter to the request DTO; the <Form methods={form}> wrapper and the *Form field wrappers in src/components/ui/form/ (InputForm, SelectForm, DatePickerForm, CheckboxForm, TextareaForm, MultiSelectForm, SliderForm, EnhancedCreatableCombobox); submit through a useForm<X> mutation hook; 400/422 details mapped onto fields with handleApiFormError; toasts through notificationAtom and errorAtom; forms in dialogs; the idempotency_key per dialog open; destructive confirmations with ConfirmDialog. Use whenever a screen creates or edits data, "bikin form tambah/edit", "validasi form", "error dari backend tidak muncul di field", "submit dua kali", "form di dalam dialog", "angka di form jadi string".'
---

# Frontend — Forms

One Zod schema per form, used by `zodResolver` in the browser (fast feedback). The backend
route validates the shared request schema again with `validate("json", ...)` (FF05). Field
names equal the request DTO field names (FF03), so the converter stays small.

```
@hris/shared Request<X>Schema ─► (FE) <X>FormSchema = Request<X>BaseSchema.extend({...}) + to<X>Request()
   ─► useForm({ resolver: zodResolver(schema), defaultValues })  +  <Form methods={form}>
   ─► submit: to<X>Request(values) → useForm<X>().create.mutateAsync(body) → service → apiFetch
        → ApiClientError 400/422 → handleApiFormError → fields │ unmapped detail → form message │ other → errorAtom toast
   ─► success: hook toast (notificationAtom) + invalidate root key; caller closes dialog or navigates
```

Route side (pages, dialogs, destructive actions): `frontend-route/templates/form-routes.md`.
Mutation hooks (`useForm<X>`, `useAction<X>`): `frontend-api-client/references/client.md`.

## 1. Schema

| Case | Schema | File |
|---|---|---|
| Form fields equal the wire body | The shared `Request<X>Schema` directly | none |
| Form needs text input for a number, a confirm field, or stricter rules | `Request<X>BaseSchema.extend({...})` + converter | `src/features/<module>/<leaf>-form.schema.ts` or `<leaf>.schema.ts` |

```ts
// src/features/master/charge-category/charge-category-form.schema.ts (real code)
export const ChargeCategoryFormSchema = RequestChargeCategoryBaseSchema.extend({
    default_charge_type: z.enum(["", "PERCENT", "FIXED"]),
    default_percent_value: z.string().trim(),          // text in the form, number on the wire
}).superRefine((value, ctx) => {
    if (value.default_charge_type === "PERCENT") {
        const percent = Number(value.default_percent_value.replace(",", "."));
        if (value.default_percent_value === "" || !Number.isFinite(percent) || percent < 0.01 || percent > 100) {
            ctx.addIssue({ code: "custom", path: ["default_percent_value"], message: "Persentase 0,01–100" });
        }
    }
});
export type ChargeCategoryFormValues = z.input<typeof ChargeCategoryFormSchema>;

export function toChargeCategoryRequest(values: ChargeCategoryFormValues): RequestChargeCategoryDTO { ... }
```

- Extend only the request schema. Never `.extend()` a response or param schema; a missing
  response field is a contract change (FD01, `backend-endpoint`).
- Zod 4 forbids `.extend()` on a refined schema. The shared file exports a `...BaseSchema`
  for that reason; extend the base, then refine.
- The converter return type is the shared DTO (FF02). A changed contract fails `typecheck` here.
- No `z.coerce.*` (FF04, F007). Convert in the converter or in the field (`numberAsString`).
- No file that only re-exports shared schemas. No named derivative DTO export (FD01).
- Messages are Indonesian (FU08). Copy the backend limits so the user sees them before submit.

## 2. Form wrapper and field components — `src/components/ui/form/`

`<Form methods={form} onSubmit={form.handleSubmit(onSubmit)}>` (`main.tsx`) wraps
`FormProvider` and a `<form>`. Every field uses a `*Form` wrapper, which renders the label,
the control, and the error text. Props, value types, and conversion rules:
`references/form-hook.md`. Features never build their own field wrapper.

## 3. Input types

| Wrapper | Value type | Notes |
|---|---|---|
| `InputForm` | `string`; with `type="number"`: `number` (empty → `0`, or `null` with `blankNumberValue={null}`) | `numberAsString` keeps the text; convert in the converter. Decimal comma: `inputMode="decimal"` + `numberAsString` |
| `TextareaForm` | `string` | `maxLength` |
| `SelectForm` | `string` (option values) | `options={[{ value, label, description? }]}`, `onValueChange`, `canSearching`, `onSearchChange` for server-side search |
| `MultiSelectForm` | array of option values | same `Option` shape |
| `CheckboxForm` | `boolean` | typed `Control<TFieldValues>` |
| `DatePickerForm` | ISO date string | `Calendar` + `Popover`; display `id` locale. Never `<input type="date">` (FU01) |
| `MonthPicker` / `MonthRangePicker` | `{ month, year }` / `{ from?, to? }` | controlled, not a `*Form` wrapper |
| `SliderForm` / `RangeSliderForm` | `number` / `[number, number]` | `valueFormat` |
| `EnhancedCreatableCombobox` | `string` (or `valueParser`) | searchable, `allowCreate`; reads the form from `<Form>` context (no `control` prop) |
| File | `File` | Hidden `<input type="file">` behind a `Button` (DS-N03); upload with `apiFetch(..., { formData })` |

- In a number `setValueAs`, map null and empty string to null; `Number(null)` is 0 (L125).

## 4. The form component

The form owns validation, field errors, the form-level message, and the pending state. The
caller owns success (close the dialog or navigate). Full dialog example and the idempotency
key pattern (FS10): `references/form-component.md`.

When a flag hides a form field, submit its loaded value, not the current form value (L382). When the form stops editing a field, a stale-version reload keeps the saved value, not the user's old copy (L556).

## 5. Server errors, dialogs, unsaved changes

- Map 400 and 422 `details` onto fields with `handleApiFormError` (FF06). The case table and the
  code are in `references/server-errors-and-dialogs.md`.
- A 5xx or a lost answer on an S11 write uses the outcome layer (FS12,
  `frontend-api-client/references/client.md` → Mutation outcome states).
- Dialog state, reset, and closing: `references/server-errors-and-dialogs.md` §6.
- A form in a side panel (`Sheet`, DS-F04) follows §6 too. With changed data, it asks "Buang
  perubahan?" before it closes (DS-O05; §7).
- Unsaved changes: the PO form has the first page guard; the item module adds the first
  side-panel guard. Use the `useBlocker` pattern of §7 for a long page form.

Bind a server-set field error to the rejected value; clear it on change and restore it on return (L196).

## 6. Destructive actions (FF08)

Use `ConfirmDialog` (`@/components/ui/dialog/dialog.confirm`, `variant="destructive"`). Its
`onConfirm` returns the action hook's `mutateAsync(id)` promise, so the dialog stays open on a
failure. Never `window.confirm`, a link, or a GET request. Template:
`frontend-route/templates/form-routes.md` → Destructive actions.

## 7. Tests

Test-first in `bun run test:logic`: the form schema and the converter, and the mutation hook
(invalidation, toast, idempotency key reuse). One component test per form shape that proves a
400/422 detail reaches its field (`src/test/master-unit/components/unit-form-dialog.test.tsx`
pattern, `bun run test:ui`). Recipes: `frontend-testing/references/patterns.md` (FQ01,
FQ02, FQ07).

## Checklist

- [ ] Schema: the shared request schema, or `Request<X>BaseSchema.extend(...)` with a converter
      typed `RequestXDTO` (FF02). No local wire mirror (FT02).
- [ ] Field names equal DTO field names (FF03). No `z.coerce` (FF04).
- [ ] `useForm<FormValues>({ resolver: zodResolver(schema), defaultValues })`; `<Form methods>`;
      only `*Form` wrappers (FF01, FU01).
- [ ] Submit: converter → `useForm<X>` hook `mutateAsync` in try/catch (FF07).
- [ ] Catch: an S11 write classifies the error first (FS12). An uncertain outcome follows DS-M07
      and stops there. A confirmed failure gets the operation's own handling first. Call
      `handleApiFormError(...)` only for an error that is still not handled. The FF06 table sets where it shows.
- [ ] Submit button disabled while `isPending`, label "Menyimpan..." (FU04). UX only.
- [ ] Dialog: reset the form when the dialog opens.
- [ ] Dialog close: `references/server-errors-and-dialogs.md` → Forms in dialogs.
- [ ] Mutations whose shared schema has `idempotency_key` follow FS10 and FS12 (`frontend-api-client/references/client.md`).
      The form side (read-only, "Kirim Ulang", close question, DS-M07) is in `references/form-component.md`.
- [ ] Every field has a label; the error text uses `text-destructive` (FU05). UI text Indonesian (FU08).
- [ ] Destructive actions through `ConfirmDialog` (FF08).
- [ ] Tests: schema, converter, hook, one 400/422 render test (FQ01, FQ02).

## References

| File | Read when |
|---|---|
| `references/form-hook.md` | Choosing or changing a field wrapper in `src/components/ui/form/`; value types and conversion |
| `references/form-component.md` | Writing a feature form dialog or page form; the idempotency key pattern |
| `references/server-errors-and-dialogs.md` | Mapping server errors, forms in dialogs, unsaved-changes guard |
