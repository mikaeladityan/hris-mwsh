import { Controller, type Control, type FieldError } from "react-hook-form";
import { InputForm } from "@/components/ui/form/input";
import { SelectForm } from "@/components/ui/form/select";
import { Label } from "@/components/ui/label";
import { Switch } from "@/components/ui/switch";
import type { ValueField } from "../parameter-value";
import type { VersionFormValues } from "../version-form.schema";

interface Props {
    fields: ValueField[];
    unit: string | null;
    control: Control<VersionFormValues>;
    errorOf: (path: string) => FieldError | undefined;
}

const limitHint = (field: ValueField): string | undefined => {
    if (field.min !== undefined && field.max !== undefined) return `Batas ${field.min}–${field.max}`;
    if (field.min !== undefined) return `Batas minimal ${field.min}`;
    if (field.max !== undefined) return `Batas maksimal ${field.max}`;
    return undefined;
};

/** One control per JSON Schema type (D4): number or text input, switch, or select for `enum`. */
export function VersionValueFields({ fields, unit, control, errorOf }: Props) {
    return (
        <div className="grid gap-4 sm:grid-cols-2">
            {fields.map((field) => {
                if (field.kind === "boolean") {
                    return (
                        <Controller
                            key={field.path}
                            name={field.path as "value"} // reason: the path of an object property is `value.<key>`, built at run time
                            control={control}
                            render={({ field: bound }) => (
                                <div className="flex items-center gap-3 self-end pb-2">
                                    <Switch id={field.path} checked={bound.value === true} onCheckedChange={bound.onChange} />
                                    <Label htmlFor={field.path}>{field.label}</Label>
                                </div>
                            )}
                        />
                    );
                }
                if (field.kind === "enum") {
                    return (
                        <SelectForm
                            key={field.path}
                            name={field.path}
                            control={control}
                            label={field.label}
                            required={field.required}
                            options={field.options ?? []}
                            error={errorOf(field.path)}
                        />
                    );
                }
                const numeric = field.kind === "integer" || field.kind === "number";
                return (
                    <div key={field.path} className="flex flex-col gap-1">
                        <InputForm
                            name={field.path}
                            control={control}
                            label={field.label}
                            required={field.required}
                            inputMode={field.kind === "integer" ? "numeric" : numeric ? "decimal" : undefined}
                            autoComplete="off"
                            suffix={unit && numeric ? <span className="text-xs text-muted-foreground">{unit}</span> : undefined}
                        />
                        {limitHint(field) && <p className="text-xs text-muted-foreground">{limitHint(field)}</p>}
                    </div>
                );
            })}
        </div>
    );
}
