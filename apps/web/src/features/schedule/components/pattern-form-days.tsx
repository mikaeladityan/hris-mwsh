import { useFormContext, useWatch } from "react-hook-form";
import { CheckboxForm } from "@/components/ui/form/checkbox";
import { InputForm } from "@/components/ui/form/input";
import { TimeInputForm } from "@/components/ui/form/time-input";
import { WEEKDAY_NAMES, type VersionContentValues } from "../pattern-form.values";

type Props = { type: "FIXED" | "FLEXIBLE" };

/** One weekday row. A day off hides the time fields (BR1). The form comes from the `<Form>` context, so the pattern and version forms share it. */
function DayRow({ index, type }: Props & { index: number }) {
    const { control, formState } = useFormContext<VersionContentValues>();
    const name = WEEKDAY_NAMES[index] ?? `Hari ${index + 1}`;
    const isDayOff = useWatch({ control, name: `days.${index}.is_day_off` });
    const errors = formState.errors.days?.[index];
    const time = (field: "start_time" | "end_time" | "earliest_start" | "latest_start" | "core_start" | "core_end", label: string) => (
        <TimeInputForm control={control} name={`days.${index}.${field}`} aria-label={`${name} ${label}`} placeholder={label} error={errors?.[field]} />
    );
    return (
        <li data-testid={`pattern-day-${index + 1}`} className="space-y-2 rounded-md border border-border p-3">
            <div className="flex items-center justify-between gap-2">
                <span className="text-sm font-bold text-foreground">{name}</span>
                <CheckboxForm control={control} name={`days.${index}.is_day_off`} label="Libur" />
            </div>
            {!isDayOff && (
                <div className="grid grid-cols-2 gap-2 md:grid-cols-4">
                    {type === "FIXED" ? (
                        <>
                            {time("start_time", "Mulai")}
                            {time("end_time", "Selesai")}
                        </>
                    ) : (
                        <>
                            {time("earliest_start", "Mulai paling awal")}
                            {time("latest_start", "Mulai paling akhir")}
                            {time("core_start", "Jam inti mulai")}
                            {time("core_end", "Jam inti selesai")}
                            <InputForm
                                control={control}
                                name={`days.${index}.min_work_minutes`}
                                type="number"
                                min={1}
                                aria-label={`${name} Kerja minimum (menit)`}
                                placeholder="Kerja minimum (menit)"
                                error={errors?.min_work_minutes}
                            />
                        </>
                    )}
                    <InputForm
                        control={control}
                        name={`days.${index}.break_minutes`}
                        type="number"
                        min={0}
                        aria-label={`${name} Istirahat (menit)`}
                        placeholder="Istirahat (menit)"
                        error={errors?.break_minutes}
                    />
                    <CheckboxForm control={control} name={`days.${index}.break_paid`} label="Istirahat berbayar" />
                </div>
            )}
        </li>
    );
}

/** Per-day rows of type Tetap and Fleksibel (schedule/ui.md → Tambah Pola). The seven rows are fixed. */
export function PatternDayRows({ type }: Props) {
    return (
        <ul className="space-y-3">
            {WEEKDAY_NAMES.map((name, index) => (
                <DayRow key={name} index={index} type={type} />
            ))}
        </ul>
    );
}
