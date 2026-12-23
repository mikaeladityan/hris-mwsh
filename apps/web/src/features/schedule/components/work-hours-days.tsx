import { useState } from "react";
import { Plus, Trash2 } from "lucide-react";
import { useFieldArray, useFormContext, useWatch } from "react-hook-form";
import { Button } from "@/components/ui/button";
import { CheckboxForm } from "@/components/ui/form/checkbox";
import { DatePickerForm } from "@/components/ui/form/date-picker";
import { InputForm } from "@/components/ui/form/input";
import { TimeInputForm } from "@/components/ui/form/time-input";
import { SelectForm, type Option } from "@/components/ui/form/select";
import { ConfirmDialog } from "@/components/ui/dialog/dialog.confirm";
import { Switch } from "@/components/ui/switch";
import { Tabs, TabsContent, TabsList, TabsTrigger } from "@/components/ui/tabs";
import { ToggleGroup, ToggleGroupItem } from "@/components/ui/toggle-group";
import { scheduleCycleWeekOf } from "@hris/shared/schedule/cycle-week";
import {
    copyWeek,
    emptyHoursRow,
    emptyPeriod,
    freeWeekdays,
    hasFilledOtherWeek,
    MAX_CYCLE_WEEKS,
    MAX_PERIODS,
    mondayOnOrAfter,
    setCycleWeeks,
    toggleWeekday,
    WEEKDAY_CHIPS,
    type DefaultBreak,
    type WorkHoursValues,
} from "../work-hours.values";

const WEEK_OPTIONS: Option[] = Array.from({ length: MAX_CYCLE_WEEKS - 1 }, (_, index) => ({ value: String(index + 2), label: `${index + 2} minggu` }));

/** `2027-05-03` becomes `03/05/2027` (the format of the sentences in ui.md → Berbeda per minggu). */
const dayMonthYear = (date: string): string => (date.length === 10 ? `${date.slice(8, 10)}/${date.slice(5, 7)}/${date.slice(0, 4)}` : "");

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

/** The periods of one row: a start, an end, and a break each, up to three (BR62). */
function PeriodFields({ group, row, defaultBreak }: { group: number; row: number; defaultBreak: DefaultBreak | undefined }) {
    const { control, formState } = useFormContext<WorkHoursValues>();
    const base = `groups.${group}.rows.${row}.periods` as const;
    const { fields, append, remove } = useFieldArray({ control, name: base });
    const errors = formState.errors.groups?.[group]?.rows?.[row]?.periods;
    return (
        <div className="space-y-2">
            {fields.map((field, period) => {
                const periodErrors = errors?.[period];
                const label = fields.length > 1 ? ` periode ${period + 1}` : "";
                return (
                    <div key={field.id} className="grid grid-cols-2 gap-2 md:grid-cols-4" data-testid={`work-hours-period-${group}-${row}-${period}`}>
                        <TimeInputForm control={control} name={`${base}.${period}.start_time`} label={`Jam Mulai${label}`} error={periodErrors?.start_time} />
                        <TimeInputForm control={control} name={`${base}.${period}.end_time`} label={`Jam Selesai${label}`} error={periodErrors?.end_time} />
                        <InputForm control={control} name={`${base}.${period}.break_minutes`} type="number" min={0} label={`Istirahat (menit)${label}`} error={periodErrors?.break_minutes} />
                        <CheckboxForm control={control} name={`${base}.${period}.break_paid`} label="Berbayar" />
                    </div>
                );
            })}
            <div className="flex gap-2">
                {fields.length < MAX_PERIODS && (
                    <Button type="button" variant="ghost" size="sm" onClick={() => append(emptyPeriod(defaultBreak))}>
                        <Plus aria-hidden className="size-4" /> Tambah Periode
                    </Button>
                )}
                {fields.length > 1 && (
                    <Button type="button" variant="ghost" size="sm" onClick={() => remove(fields.length - 1)}>
                        <Trash2 aria-hidden className="size-4" /> Hapus Periode
                    </Button>
                )}
            </div>
        </div>
    );
}

function WeekRows({ group, week, defaultBreak }: { group: number; week: number; defaultBreak: DefaultBreak | undefined }) {
    const { control, formState, getValues } = useFormContext<WorkHoursValues>();
    const { fields, append, remove } = useFieldArray({ control, name: `groups.${group}.rows` });
    const errors = formState.errors.groups?.[group]?.rows;
    const free = freeWeekdays(getValues(`groups.${group}.rows`) ?? [], week);
    const visible = fields.map((field, row) => ({ field, row })).filter(({ field }) => field.week_no === week);
    const firstRow = visible[0]?.row;
    return (
        <div className="space-y-3">
            <ul className="space-y-3">
                {visible.map(({ field, row }) => (
                    <li key={field.id} data-testid={`work-hours-row-${group}-${row}`} className="space-y-2 rounded-md border border-border p-3">
                        <div className="flex items-center justify-between gap-2">
                            <DayChips group={group} row={row} />
                            {row !== firstRow && (
                                <Button type="button" variant="ghost" size="sm" aria-label={`Hapus baris ${row + 1}`} onClick={() => remove(row)}>
                                    <Trash2 aria-hidden className="size-4" />
                                </Button>
                            )}
                        </div>
                        <PeriodFields group={group} row={row} defaultBreak={defaultBreak} />
                        {errors?.[row]?.weekdays?.message && <p className="text-xs text-destructive">{errors[row]?.weekdays?.message}</p>}
                    </li>
                ))}
            </ul>
            {free.length > 0 && (
                <Button type="button" variant="ghost" size="sm" onClick={() => append(emptyHoursRow([free[0] ?? 6], defaultBreak, week))}>
                    <Plus aria-hidden className="size-4" /> Tambah Hari Berbeda
                </Button>
            )}
        </div>
    );
}

/** A tab shows a mark when a row of its week has an error (ui.md → Berbeda per minggu). */
function weekHasError(rows: readonly { week_no: number }[], errors: unknown, week: number): boolean {
    if (!Array.isArray(errors)) return false;
    return rows.some((row, index) => row.week_no === week && errors[index] !== undefined);
}

/**
 * The work days of a Jam Tetap group: one list of rows for a pattern of one week, one tab for each week for an
 * alternating pattern (BR61). A row holds the periods of its days (BR62).
 */
export function WorkHoursDays({ group, defaultBreak }: { group: number; defaultBreak: DefaultBreak | undefined }) {
    const { control, setValue, getValues, formState } = useFormContext<WorkHoursValues>();
    const weeks = useWatch({ control, name: `groups.${group}.cycle_weeks` });
    const anchor = useWatch({ control, name: `groups.${group}.cycle_anchor` });
    const validFrom = useWatch({ control, name: `groups.${group}.valid_from` });
    const rows = useWatch({ control, name: `groups.${group}.rows` });
    const [week, setWeek] = useState("1");
    const [confirmOff, setConfirmOff] = useState(false);
    const errors = formState.errors.groups?.[group];

    const applyWeeks = (next: number) => {
        setValue(`groups.${group}.cycle_weeks`, next, { shouldDirty: true });
        setValue(`groups.${group}.rows`, setCycleWeeks(getValues(`groups.${group}.rows`), next), { shouldDirty: true });
        if (Number(week) > next) setWeek("1");
    };
    const turnOn = () => {
        applyWeeks(2);
        setValue(`groups.${group}.cycle_anchor`, mondayOnOrAfter(getValues(`groups.${group}.valid_from`)), { shouldDirty: true });
    };
    const turnOff = () => {
        applyWeeks(1);
        setValue(`groups.${group}.cycle_anchor`, "", { shouldDirty: true });
        setConfirmOff(false);
    };

    const alternating = weeks > 1;
    const weekOfStart = alternating && anchor && validFrom ? scheduleCycleWeekOf(validFrom, anchor, weeks) : null;

    return (
        <div className="space-y-3">
            <h3 className="text-sm font-bold text-foreground">Hari Kerja</h3>
            <div className="flex items-center gap-2">
                <Switch
                    id={`work-hours-alternate-${group}`}
                    aria-label="Berbeda per minggu"
                    checked={alternating}
                    onCheckedChange={(on) => (on ? turnOn() : hasFilledOtherWeek(getValues(`groups.${group}.rows`)) ? setConfirmOff(true) : turnOff())}
                />
                <label htmlFor={`work-hours-alternate-${group}`} className="text-sm text-foreground">
                    Berbeda per minggu
                </label>
            </div>
            {alternating && (
                <div className="space-y-3">
                    <div className="grid gap-4 md:grid-cols-2">
                        <SelectForm
                            control={control}
                            name={`groups.${group}.cycle_weeks`}
                            label="Berulang setiap"
                            options={WEEK_OPTIONS}
                            required
                            error={errors?.cycle_weeks}
                            onValueChange={(value) => applyWeeks(Number(value))}
                        />
                        <DatePickerForm control={control} name={`groups.${group}.cycle_anchor`} label="Senin Minggu ke-1" placeholder="Pilih tanggal" required error={errors?.cycle_anchor} />
                    </div>
                    {anchor && (
                        <p className="text-xs text-muted-foreground">
                            {`Pola ini berulang setiap ${weeks} minggu, mulai Senin ${dayMonthYear(anchor)}.`}
                            {weekOfStart !== null && validFrom ? ` Senin ${dayMonthYear(mondayOnOrAfter(validFrom))} jatuh di Minggu ${scheduleCycleWeekOf(mondayOnOrAfter(validFrom), anchor, weeks)}.` : ""}
                        </p>
                    )}
                </div>
            )}
            {alternating ? (
                <Tabs value={week} onValueChange={setWeek}>
                    <TabsList>
                        {Array.from({ length: weeks }, (_, index) => index + 1).map((number) => (
                            <TabsTrigger key={number} value={String(number)}>
                                {`Minggu ${number}`}
                                {weekHasError(rows ?? [], errors?.rows, number) && <span aria-label="ada kesalahan"> •</span>}
                            </TabsTrigger>
                        ))}
                    </TabsList>
                    {Array.from({ length: weeks }, (_, index) => index + 1).map((number) => (
                        <TabsContent key={number} value={String(number)} className="space-y-3">
                            {number > 1 && (
                                <Button type="button" variant="outline" size="sm" onClick={() => setValue(`groups.${group}.rows`, copyWeek(getValues(`groups.${group}.rows`), 1, number), { shouldDirty: true })}>
                                    Salin dari Minggu 1
                                </Button>
                            )}
                            <WeekRows group={group} week={number} defaultBreak={defaultBreak} />
                        </TabsContent>
                    ))}
                </Tabs>
            ) : (
                <WeekRows group={group} week={1} defaultBreak={defaultBreak} />
            )}
            <ConfirmDialog
                open={confirmOff}
                onOpenChange={setConfirmOff}
                title="Matikan Berbeda per Minggu?"
                description="Isi minggu lain akan dihapus."
                confirmLabel="Hapus"
                variant="destructive"
                onConfirm={turnOff}
            />
        </div>
    );
}
