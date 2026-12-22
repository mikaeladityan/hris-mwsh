import { Plus, Trash2 } from "lucide-react";
import { useFieldArray, type UseFormReturn } from "react-hook-form";
import { Button } from "@/components/ui/button";
import { CheckboxForm } from "@/components/ui/form/checkbox";
import { InputForm } from "@/components/ui/form/input";
import { emptyShift, type PatternFormValues } from "../pattern-form.values";

type Props = { form: UseFormReturn<PatternFormValues> };

/** The shift list of type Shift: add and remove rows (AC3). */
export function PatternShiftRows({ form }: Props) {
    const { control, formState } = form;
    const { fields, append, remove } = useFieldArray({ control, name: "shifts" });
    const listError = formState.errors.shifts?.message ?? formState.errors.shifts?.root?.message;
    return (
        <div className="space-y-3">
            <ul className="space-y-3">
                {fields.map((field, index) => {
                    const errors = formState.errors.shifts?.[index];
                    const label = `Shift ${index + 1}`;
                    return (
                        <li key={field.id} data-testid={`pattern-shift-${index + 1}`} className="space-y-2 rounded-md border border-border p-3">
                            <div className="flex items-center justify-between gap-2">
                                <span className="text-sm font-bold text-foreground">{label}</span>
                                <Button type="button" variant="ghost" size="sm" aria-label={`Hapus ${label}`} onClick={() => remove(index)}>
                                    <Trash2 aria-hidden className="size-4" />
                                </Button>
                            </div>
                            <div className="grid grid-cols-2 gap-2 md:grid-cols-4">
                                <InputForm control={control} name={`shifts.${index}.code`} aria-label={`${label} Kode`} placeholder="Kode" maxLength={20} error={errors?.code} />
                                <InputForm control={control} name={`shifts.${index}.name`} aria-label={`${label} Nama`} placeholder="Nama" maxLength={100} error={errors?.name} />
                                <InputForm control={control} name={`shifts.${index}.start_time`} type="time" aria-label={`${label} Mulai`} error={errors?.start_time} />
                                <InputForm control={control} name={`shifts.${index}.end_time`} type="time" aria-label={`${label} Selesai`} error={errors?.end_time} />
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
                            </div>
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
