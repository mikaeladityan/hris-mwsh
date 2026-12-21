# Frontend forms — form wrapper and field components

Rules: FF01, FF04, FU01, FU05, FT01.

## 2. Form wrapper and field components — `src/components/ui/form/`

The app has no form hook factory. Each feature calls `useForm` from `react-hook-form` with
`zodResolver`, and renders the shared wrappers. The wrappers exist once; features never copy
or redefine them.

```tsx
// src/components/ui/form/main.tsx (real code)
interface FormProps {
    children: React.ReactNode;
    methods: UseFormReturn<any>;          // accepted FT01 exception: generic primitive
    className?: string;
    onSubmit?: (e: React.FormEvent) => void;
}

export const Form = ({ children, methods, className, onSubmit, ...rest }: FormProps) => (
    <FormProvider {...methods}>
        <form {...rest} onSubmit={onSubmit} className={cn(className)}>{children}</form>
    </FormProvider>
);
```

```tsx
// Feature usage
const form = useForm<ChargeCategoryFormValues>({
    resolver: zodResolver(ChargeCategoryFormSchema),
    defaultValues: EMPTY,
});

<Form methods={form} onSubmit={form.handleSubmit(onSubmit)} className="flex flex-col gap-4">
    <InputForm name="name" control={form.control} label="Nama jenis biaya" placeholder="Bea Masuk"
        error={form.formState.errors.name} />
    <SelectForm name="treatment" control={form.control} label="Perlakuan" options={TREATMENT_OPTIONS}
        error={form.formState.errors.treatment} />
    <CheckboxForm name="is_active" control={form.control} label="Aktif (bisa dipilih di PO)" />
</Form>
```

- Type the form with the form values type: `useForm<ChargeCategoryFormValues>`. A feature
  component that owns its schema never uses `Control<any>` (FT01).
- The `control?: any` prop of the wrappers (`input.tsx`, `select.tsx`, `text.area.tsx`,
  `multi.select.tsx`, `slider.tsx`) and `UseFormReturn<any>` in `main.tsx` are the one accepted
  `any` exception: generic primitives that every schema uses. `CheckboxForm` and
  `DatePickerForm` already take a typed `Control<TFieldValues>`; new wrappers follow them.
- `EnhancedCreatableCombobox` reads the form through `useController({ name })` from the
  `<Form>` context. It works only inside `<Form methods={form}>`.
- Pass `error={form.formState.errors.<field>}` when the field needs the message of a nested
  path. Without it, the wrapper shows its own `fieldState.error`.

### Field rules

| Rule | Detail |
|---|---|
| Label | Every wrapper renders `label` with `text-[10px] font-extrabold uppercase text-muted-foreground`. Always pass a label or an `aria-label` (FU05) |
| Error | The wrapper renders the message as `<p role="alert" className="text-destructive text-xs">` |
| Required mark | `required` adds a red `*` |
| Read-only | `readOnly` on `InputForm`, `disabled` on `SelectForm` / `CheckboxForm` (for example a system record) |
| Number input | `InputForm type="number"` returns a number (empty → `0`). `blankNumberValue={null}` returns `null` for empty. `numberAsString` returns the raw text; the converter parses it. The wheel does not change the value |
| Decimal with comma | `inputMode="decimal"` + `numberAsString`, then `Number(text.replace(",", "."))` in the converter |
| Search in a select | `canSearching` filters options locally; `onSearchChange` hands the text to a server-side query |

### Conversion at the form boundary (FF04)

The wire schema is strict: numbers are `z.number()`, booleans `z.boolean()`. The form converts
before the service call, never with `z.coerce.*` (F007 fails the gate).

```ts
// Form (strings) → wire body (strict numbers / null). Called after the schema validated the input.
export function toChargeCategoryRequest(values: ChargeCategoryFormValues): RequestChargeCategoryDTO {
    return {
        name: values.name, treatment: values.treatment, billed_by: values.billed_by,
        is_active: values.is_active ?? true,
        default_charge_type: values.default_charge_type === "" ? null : values.default_charge_type,
        default_percent_value: values.default_charge_type === "PERCENT"
            ? Number(values.default_percent_value.replace(",", "."))
            : null,
    };
}
```

- A select with "no value" uses `""` in the form and `null` on the wire.
- A hidden field (shown only for one choice) is cleared when the choice changes:
  `onValueChange={(type) => { if (type !== "PERCENT") form.setValue("default_percent_value", ""); }}`,
  and the converter ignores a stale value.
- Read the current value of another field with `useWatch({ control: form.control, name })`.

### Missing wrapper

A new field type is a new primitive in `src/components/ui/form/` (`frontend-ui`, DS-N04,
DS-N05): semantic tokens, keyboard and focus ring, `className` through `cn()`, a typed
`Control<TFieldValues>`, no business logic.
