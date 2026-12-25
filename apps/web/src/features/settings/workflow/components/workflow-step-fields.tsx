import { useMemo } from "react";
import { useFieldArray, useWatch, type Control, type FieldErrors } from "react-hook-form";
import { ArrowDown, ArrowUp } from "lucide-react";
import { Button } from "@/components/ui/button";
import { InputForm } from "@/components/ui/form/input";
import { SelectForm } from "@/components/ui/form/select";
import { ALWAYS, emptyStep, type WorkflowVersionFormValues } from "../workflow-form.schema";

const MAX_STEPS = 10;

/** The kind of a step. `Atasan Langsung` is the Atasan of the employee of the request, so it has no permission key. */
const KIND_OPTIONS = [
    { value: "PERMISSION", label: "Pemegang Izin" },
    { value: "ATASAN", label: "Atasan Langsung" },
];

interface Props {
    control: Control<WorkflowVersionFormValues>;
    errors: FieldErrors<WorkflowVersionFormValues>;
    approverPermissions: string[];
    conditions: string[];
    /** `allows_atasan` of the process. Only then the editor offers the kind `Atasan Langsung`. */
    allowsAtasan: boolean;
    /** Clears the key of a row when its kind becomes `Atasan Langsung`. */
    onKindChange: (index: number, kind: string) => void;
}

/** Line items of the steps (`ui.md` → Workflow version form). The row order is the step order, from 1. */
export function WorkflowStepFields({ control, errors, approverPermissions, conditions, allowsAtasan, onKindChange }: Props) {
    const { fields, append, remove, move } = useFieldArray({ control, name: "steps" });
    const steps = useWatch({ control, name: "steps" });
    const permissionOptions = useMemo(() => approverPermissions.map((value) => ({ value, label: value })), [approverPermissions]);
    const conditionOptions = useMemo(
        () => [{ value: ALWAYS, label: "Selalu" }, ...conditions.map((value) => ({ value, label: value }))],
        [conditions],
    );
    const listError = errors.steps?.message ?? errors.steps?.root?.message;

    return (
        <div className="flex flex-col gap-3">
            {fields.map((field, index) => {
                const rowErrors = errors.steps?.[index];
                return (
                    <div key={field.id} className="flex flex-col gap-3 rounded-md border border-border p-3">
                        <div className="flex items-center justify-between gap-2">
                            <h4 className="text-xs font-bold text-foreground">Langkah {index + 1}</h4>
                            <div className="flex items-center gap-1">
                                <Button type="button" size="icon" variant="ghost" aria-label={`Naikkan langkah ${index + 1}`} disabled={index === 0} onClick={() => move(index, index - 1)}>
                                    <ArrowUp className="size-4" aria-hidden />
                                </Button>
                                <Button
                                    type="button"
                                    size="icon"
                                    variant="ghost"
                                    aria-label={`Turunkan langkah ${index + 1}`}
                                    disabled={index === fields.length - 1}
                                    onClick={() => move(index, index + 1)}
                                >
                                    <ArrowDown className="size-4" aria-hidden />
                                </Button>
                                <Button type="button" size="sm" variant="ghost" disabled={fields.length === 1} onClick={() => remove(index)}>
                                    Keluarkan
                                </Button>
                            </div>
                        </div>
                        <div className="grid gap-4 sm:grid-cols-2">
                            {allowsAtasan && (
                                <SelectForm
                                    name={`steps.${index}.approver_kind`}
                                    control={control}
                                    label="Jenis Penyetuju"
                                    required
                                    options={KIND_OPTIONS}
                                    error={rowErrors?.approver_kind}
                                    onValueChange={(kind) => onKindChange(index, kind)}
                                />
                            )}
                            {steps?.[index]?.approver_kind === "ATASAN" ? (
                                <p className="self-end pb-2 text-sm text-muted-foreground">Penyetuju adalah atasan langsung karyawan pemohon.</p>
                            ) : (
                                <SelectForm
                                    name={`steps.${index}.approver_permission`}
                                    control={control}
                                    label="Penyetuju"
                                    required
                                    options={permissionOptions}
                                    error={rowErrors?.approver_permission}
                                />
                            )}
                            <SelectForm
                                name={`steps.${index}.condition`}
                                control={control}
                                label="Kondisi"
                                options={conditionOptions}
                                error={rowErrors?.condition}
                            />
                            <InputForm
                                name={`steps.${index}.time_limit_hours`}
                                control={control}
                                label="Batas Waktu (jam)"
                                required
                                type="number"
                                inputMode="numeric"
                                min={1}
                                max={720}
                                blankNumberValue={null}
                                autoComplete="off"
                                error={rowErrors?.time_limit_hours}
                            />
                            <SelectForm
                                name={`steps.${index}.escalation_permission`}
                                control={control}
                                label="Eskalasi Ke"
                                required
                                options={permissionOptions}
                                error={rowErrors?.escalation_permission}
                            />
                        </div>
                    </div>
                );
            })}
            {listError && (
                <p role="alert" className="text-xs text-destructive">
                    {listError}
                </p>
            )}
            <Button type="button" variant="outline" size="sm" className="w-fit" disabled={fields.length >= MAX_STEPS} onClick={() => append(emptyStep())}>
                + Tambah Langkah
            </Button>
        </div>
    );
}
