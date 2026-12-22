import { Plus, Trash2 } from "lucide-react";
import { useFieldArray, useFormContext, useWatch } from "react-hook-form";
import { Button } from "@/components/ui/button";
import { Card, CardContent } from "@/components/ui/card";
import { CheckboxForm } from "@/components/ui/form/checkbox";
import { DatePickerForm } from "@/components/ui/form/date-picker";
import { InputForm } from "@/components/ui/form/input";
import { SelectForm, type Option } from "@/components/ui/form/select";
import { ToggleGroup, ToggleGroupItem } from "@/components/ui/toggle-group";
import { TARGET_LEVEL_LABELS } from "../schedule.labels";
import {
    emptyHoursRow,
    freeWeekdays,
    newShiftRow,
    toggleWeekday,
    WEEKDAY_CHIPS,
    type DefaultBreak,
    type WorkHoursValues,
} from "../work-hours.values";
import { WorkHoursTargetField } from "./work-hours-targets";

const TYPE_OPTIONS: Option[] = [
    { value: "FIXED", label: "Jam Tetap" },
    { value: "SHIFT", label: "Shift" },
];
const LEVEL_OPTIONS: Option[] = Object.entries(TARGET_LEVEL_LABELS).map(([value, label]) => ({ value, label }));

interface Props {
    index: number;
    defaultBreak: DefaultBreak | undefined;
    /** A group that exists already is read only: its pattern is created (BR57). */
    done: boolean;
    canRemove: boolean;
    onRemove: () => void;
}

/** The weekday chips of one row. Keyboard: Tab to the group, arrow keys between chips, Space or Enter toggles (Radix). */
function DayChips({ group, row }: { group: number; row: number }) {
    const { control, setValue, getValues } = useFormContext<WorkHoursValues>();
    const weekdays = useWatch({ control, name: `groups.${group}.rows.${row}.weekdays` }) ?? [];
    return (
        <ToggleGroup
            type="multiple"
            variant="outline"
            size="sm"
            aria-label={`Hari kerja baris ${row + 1}`}
            value={weekdays.map(String)}
            className="flex-wrap"
            onValueChange={(next) => {
                const changed = [1, 2, 3, 4, 5, 6, 7].find((day) => weekdays.includes(day) !== next.includes(String(day)));
                if (changed === undefined) return;
                const rows = toggleWeekday(getValues(`groups.${group}.rows`), row, changed);
                setValue(`groups.${group}.rows`, rows, { shouldDirty: true, shouldValidate: true });
            }}
        >
            {WEEKDAY_CHIPS.map((name, day) => (
                <ToggleGroupItem key={name} value={String(day + 1)} aria-label={name} className="min-w-10 flex-none">
                    {name}
                </ToggleGroupItem>
            ))}
        </ToggleGroup>
    );
}

function HoursRows({ group, defaultBreak }: { group: number; defaultBreak: DefaultBreak | undefined }) {
    const { control, formState, getValues } = useFormContext<WorkHoursValues>();
    const { fields, append, remove } = useFieldArray({ control, name: `groups.${group}.rows` });
    const errors = formState.errors.groups?.[group]?.rows;
    const free = freeWeekdays(getValues(`groups.${group}.rows`) ?? []);
    return (
        <div className="space-y-3">
            <h3 className="text-sm font-bold text-foreground">Hari Kerja</h3>
            <ul className="space-y-3">
                {fields.map((field, row) => {
                    const rowErrors = errors?.[row];
                    const label = `Baris ${row + 1}`;
                    return (
                        <li key={field.id} data-testid={`work-hours-row-${group}-${row}`} className="space-y-2 rounded-md border border-border p-3">
                            <div className="flex items-center justify-between gap-2">
                                <DayChips group={group} row={row} />
                                {row > 0 && (
                                    <Button type="button" variant="ghost" size="sm" aria-label={`Hapus ${label}`} onClick={() => remove(row)}>
                                        <Trash2 aria-hidden className="size-4" />
                                    </Button>
                                )}
                            </div>
                            <div className="grid grid-cols-2 gap-2 md:grid-cols-4">
                                <InputForm control={control} name={`groups.${group}.rows.${row}.start_time`} type="time" label="Jam Mulai" error={rowErrors?.start_time} />
                                <InputForm control={control} name={`groups.${group}.rows.${row}.end_time`} type="time" label="Jam Selesai" error={rowErrors?.end_time} />
                                <InputForm
                                    control={control}
                                    name={`groups.${group}.rows.${row}.break_minutes`}
                                    type="number"
                                    min={0}
                                    label="Istirahat (menit)"
                                    error={rowErrors?.break_minutes}
                                />
                                <CheckboxForm control={control} name={`groups.${group}.rows.${row}.break_paid`} label="Berbayar" />
                            </div>
                            {rowErrors?.weekdays?.message && <p className="text-xs text-destructive">{rowErrors.weekdays.message}</p>}
                        </li>
                    );
                })}
            </ul>
            {free.length > 0 && (
                <Button type="button" variant="ghost" size="sm" onClick={() => append(emptyHoursRow([free[0] ?? 6], defaultBreak))}>
                    <Plus aria-hidden className="size-4" /> Tambah Hari Berbeda
                </Button>
            )}
        </div>
    );
}

function ShiftRows({ group, defaultBreak }: { group: number; defaultBreak: DefaultBreak | undefined }) {
    const { control, formState } = useFormContext<WorkHoursValues>();
    const { fields, append, remove } = useFieldArray({ control, name: `groups.${group}.shifts` });
    const errors = formState.errors.groups?.[group]?.shifts;
    const listError = errors?.message ?? errors?.root?.message;
    return (
        <div className="space-y-3">
            <h3 className="text-sm font-bold text-foreground">Daftar Shift</h3>
            <ul className="space-y-3">
                {fields.map((field, shift) => {
                    const shiftErrors = errors?.[shift];
                    const base = `groups.${group}.shifts.${shift}` as const;
                    const label = `Shift ${shift + 1}`;
                    return (
                        <li key={field.id} data-testid={`work-hours-shift-${group}-${shift}`} className="space-y-2 rounded-md border border-border p-3">
                            <div className="flex items-center justify-between gap-2">
                                <span className="text-sm font-bold text-foreground">{label}</span>
                                <Button type="button" variant="ghost" size="sm" aria-label={`Hapus ${label}`} onClick={() => remove(shift)}>
                                    <Trash2 aria-hidden className="size-4" />
                                </Button>
                            </div>
                            <div className="grid grid-cols-2 gap-2 md:grid-cols-4">
                                <InputForm control={control} name={`${base}.code`} label="Kode" maxLength={20} error={shiftErrors?.code} />
                                <InputForm control={control} name={`${base}.name`} label="Nama" maxLength={100} error={shiftErrors?.name} />
                                <InputForm control={control} name={`${base}.start_time`} type="time" label="Jam Mulai" error={shiftErrors?.start_time} />
                                <InputForm control={control} name={`${base}.end_time`} type="time" label="Jam Selesai" error={shiftErrors?.end_time} />
                                <InputForm control={control} name={`${base}.break_minutes`} type="number" min={0} label="Istirahat (menit)" error={shiftErrors?.break_minutes} />
                                <CheckboxForm control={control} name={`${base}.break_paid`} label="Berbayar" />
                                <CheckboxForm control={control} name={`${base}.ends_next_day`} label="Selesai hari berikutnya" />
                            </div>
                        </li>
                    );
                })}
            </ul>
            {listError && <p className="text-xs text-destructive">{listError}</p>}
            <Button type="button" variant="outline" size="sm" onClick={() => append(newShiftRow(defaultBreak))}>
                <Plus aria-hidden className="size-4" /> Tambah Shift
            </Button>
        </div>
    );
}

/** One group card: name, type, work days with hours and break, target, start date (ui.md → Atur Jam Kerja). */
export function WorkHoursGroup({ index, defaultBreak, done, canRemove, onRemove }: Props) {
    const { control, formState, setValue, getValues } = useFormContext<WorkHoursValues>();
    const type =useWatch({ control, name: `groups.${index}.pattern_type` });
    const level = useWatch({ control, name: `groups.${index}.target_level` });
    const errors = formState.errors.groups?.[index];
    return (
        <Card className="rounded-md border-border shadow-none" data-testid={`work-hours-group-${index}`}>
            <CardContent className="space-y-6 p-4 md:p-6">
                <fieldset disabled={done} className="contents">
                    <div className="flex items-center justify-between gap-2">
                        <h2 className="text-sm font-bold text-foreground">Kelompok {index + 1}</h2>
                        {canRemove && !done && (
                            <Button type="button" variant="ghost" size="sm" onClick={onRemove}>
                                <Trash2 aria-hidden className="size-4" /> Hapus Kelompok
                            </Button>
                        )}
                    </div>
                    <div className="grid gap-4 md:grid-cols-2">
                        <InputForm control={control} name={`groups.${index}.name`} label="Nama Pola" required maxLength={100} error={errors?.name} />
                        <SelectForm
                            control={control}
                            name={`groups.${index}.pattern_type`}
                            label="Tipe"
                            options={TYPE_OPTIONS}
                            required
                            error={errors?.pattern_type}
                            onValueChange={(value) => {
                                if (value === "SHIFT" && getValues(`groups.${index}.shifts`).length === 0) {
                                    setValue(`groups.${index}.shifts`, [newShiftRow(defaultBreak)]);
                                }
                            }}
                        />
                    </div>
                    {type === "SHIFT" ? <ShiftRows group={index} defaultBreak={defaultBreak} /> : <HoursRows group={index} defaultBreak={defaultBreak} />}
                    <div className="space-y-4">
                        <h3 className="text-sm font-bold text-foreground">Berlaku untuk</h3>
                        <div className="grid gap-4 md:grid-cols-2">
                            <SelectForm
                                control={control}
                                name={`groups.${index}.target_level`}
                                label="Level"
                                options={LEVEL_OPTIONS}
                                required
                                error={errors?.target_level}
                                // A target of another level is not valid for this one.
                                onValueChange={() => setValue(`groups.${index}.target_ids`, [], { shouldDirty: true })}
                            />
                            <DatePickerForm control={control} name={`groups.${index}.valid_from`} label="Mulai Berlaku" placeholder="Pilih tanggal" required error={errors?.valid_from} />
                        </div>
                        <WorkHoursTargetField group={index} level={level} />
                    </div>
                </fieldset>
            </CardContent>
        </Card>
    );
}
