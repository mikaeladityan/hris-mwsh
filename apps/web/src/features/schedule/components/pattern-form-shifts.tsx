import { Plus, Trash2 } from "lucide-react";
import { useFieldArray, useFormContext } from "react-hook-form";
import { Button } from "@/components/ui/button";
import { CheckboxForm } from "@/components/ui/form/checkbox";
import { InputForm } from "@/components/ui/form/input";
import { TimeInputForm } from "@/components/ui/form/time-input";
import { emptyShift, type VersionContentValues } from "../pattern-form.values";

type Props = {
    /** Codes of the shifts that a roster or a begun version uses (BR38). Their rows are read-only and cannot be removed. */
    usedCodes?: ReadonlySet<string>;
};

export const SHIFT_IN_USE_HINT = "Shift ini sudah dipakai. Buat shift baru.";

/** The shift list of type Shift: add and remove rows (AC3). The form comes from the `<Form>` context. */
export function PatternShiftRows({ usedCodes }: Props) {
    const { control, formState } = useFormContext<VersionContentValues>();
    const { fields, append, remove } = useFieldArray({ control, name: "shifts" });
    const listError = formState.errors.shifts?.message ?? formState.errors.shifts?.root?.message;
    return (
        <div className="space-y-3">
            <ul className="space-y-3">
                {fields.map((field, index) => {
                    const errors = formState.errors.shifts?.[index];
                    const label = `Shift ${index + 1}`;
                    const used = usedCodes?.has(field.code) === true;
                    return (
                        <li key={field.id} data-testid={`pattern-shift-${index + 1}`} className="space-y-2 rounded-md border border-border p-3">
                            <div className="flex items-center justify-between gap-2">
                                <span className="text-sm font-bold text-foreground">{label}</span>
                                {!used && (
                                    <Button type="button" variant="ghost" size="sm" aria-label={`Hapus ${label}`} onClick={() => remove(index)}>
                                        <Trash2 aria-hidden className="size-4" />
                                    </Button>
                                )}
                            </div>
                            {used && <p className="text-xs text-muted-foreground">{SHIFT_IN_USE_HINT}</p>}
                            <fieldset disabled={used} className="grid grid-cols-2 gap-2 md:grid-cols-4">
                                <InputForm control={control} name={`shifts.${index}.code`} aria-label={`${label} Kode`} placeholder="Kode" maxLength={20} error={errors?.code} />
                                <InputForm control={control} name={`shifts.${index}.name`} aria-label={`${label} Nama`} placeholder="Nama" maxLength={100} error={errors?.name} />
                                <TimeInputForm control={control} name={`shifts.${index}.start_time`} aria-label={`${label} Mulai`} error={errors?.start_time} />
                                <TimeInputForm control={control} name={`shifts.${index}.end_time`} aria-label={`${label} Selesai`} error={errors?.end_time} />
                                <InputForm
                                    control={control}
                                    name={`shifts.${index}.break_minutes`}
                                    type="number"
                                    min={0}
                                    aria-label={`${label} Istirahat (menit)`}
                                    placeholder="Istirahat (menit)"
                                    error={errors?.break_minutes}
                                />
                                <CheckboxForm control={control} name={`shifts.${index}.break_paid`} label="Istirahat berbayar" />
                                <CheckboxForm control={control} name={`shifts.${index}.ends_next_day`} label="Selesai hari berikutnya" />
                            </fieldset>
                        </li>
                    );
                })}
            </ul>
            {listError && <p className="text-xs text-destructive">{listError}</p>}
            <Button type="button" variant="outline" size="sm" onClick={() => append(emptyShift())}>
                <Plus aria-hidden className="size-4" /> Tambah Shift
            </Button>
        </div>
    );
}
