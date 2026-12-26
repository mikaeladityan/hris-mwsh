import type { Control, FieldErrors } from "react-hook-form";
import { DatePickerForm } from "@/components/ui/form/date-picker";
import { SelectForm, type Option } from "@/components/ui/form/select";
import { TextareaForm } from "@/components/ui/form/text.area";
import { TimeInputForm } from "@/components/ui/form/time-input";
import { Label } from "@/components/ui/label";
import { RadioGroup, RadioGroupItem } from "@/components/ui/radio-group";
import type { AttendanceRequestKindDTO, PermohonanTypeOptionDTO } from "@/lib/contract-types";
import type { PermohonanFormValues } from "../permohonan-form.values";
import { ATTENDANCE_KIND_LABELS, DAY_CHANGE_LABELS, DAY_PART_LABELS, FORM_KIND_OPTIONS } from "../permohonan.labels";

interface RadioProps {
    label: string;
    value: string;
    options: ReadonlyArray<{ value: string; label: string }>;
    onChange: (value: string) => void;
    idPrefix: string;
    disabled?: boolean;
}

/** One radio group with a visible heading (DS-F03). */
export function RadioField({ label, value, options, onChange, idPrefix, disabled }: RadioProps) {
    return (
        <fieldset className="flex flex-col gap-2" disabled={disabled}>
            <legend className="block text-[10px] font-extrabold uppercase text-muted-foreground">{label}</legend>
            <RadioGroup aria-label={label} value={value} onValueChange={onChange} className="gap-2">
                {options.map((option) => (
                    <div key={option.value} className="flex items-center gap-2">
                        <RadioGroupItem id={`${idPrefix}-${option.value}`} value={option.value} />
                        <Label htmlFor={`${idPrefix}-${option.value}`}>{option.label}</Label>
                    </div>
                ))}
            </RadioGroup>
        </fieldset>
    );
}

interface Props {
    control: Control<PermohonanFormValues>;
    errors: FieldErrors<PermohonanFormValues>;
    values: PermohonanFormValues;
    types: readonly PermohonanTypeOptionDTO[];
    dayChangeAllowed: boolean;
    /** The sub-kinds that the server offers for an attendance fix. Empty: the kind is not offered. */
    attendanceKinds: readonly AttendanceRequestKindDTO[];
    /** The zone of the work location. The proposed times are local times of this zone. Null: not known. */
    timeZone: string | null;
    setValue: (name: "kind" | "day_part" | "change_kind", value: string) => void;
    /** A message of the preview for a field, shown when the form holds no message of its own for it. */
    problem: { field: "leave_type_id" | "start_date" | "work_date" | null; message: string } | null;
    disabled: boolean;
}

const PART_OPTIONS = Object.entries(DAY_PART_LABELS).map(([value, label]) => ({ value, label }));
const CHANGE_OPTIONS = Object.entries(DAY_CHANGE_LABELS).map(([value, label]) => ({ value, label }));

/** The fields change with the kind (ui.md → Create). The kind comes first because it decides the rest. */
export function PermohonanFormFields({ control, errors, values, types, dayChangeAllowed, attendanceKinds, timeZone, setValue, problem, disabled }: Props) {
    const typeOptions: Option[] = types.map((type) => ({ value: type.id, label: type.name }));
    const attendanceOptions: Option[] = attendanceKinds.map((kind) => ({ value: kind, label: ATTENDANCE_KIND_LABELS[kind] }));
    const chosen = types.find((type) => type.id === values.leave_type_id);
    const kindOptions = FORM_KIND_OPTIONS.filter((option) => {
        if (option.value === "DAY_CHANGE") return dayChangeAllowed;
        if (option.value === "ATTENDANCE") return attendanceKinds.length > 0;
        return true;
    });
    const askIn = values.attendance_kind === "FORGOT_CLOCK_IN" || values.attendance_kind === "DEVICE_OR_NETWORK_FAILURE";
    const askOut = values.attendance_kind === "FORGOT_CLOCK_OUT" || values.attendance_kind === "DEVICE_OR_NETWORK_FAILURE";
    const problemFor = (field: "leave_type_id" | "start_date" | "work_date") => (problem?.field === field ? { message: problem.message } : undefined);
    // A half day makes sense for one day only, and only for a type that allows it.
    const oneDay = values.end_date === "" || values.end_date === values.start_date;
    const showPart = values.kind === "TIME_OFF" && chosen?.allows_half_day === true && oneDay;

    return (
        <div className="flex flex-col gap-4">
            <RadioField label="Jenis Permohonan" idPrefix="kind" value={values.kind} options={kindOptions} onChange={(value) => setValue("kind", value)} disabled={disabled} />

            {values.kind === "TIME_OFF" ? (
                <>
                    <SelectForm control={control} name="leave_type_id" label="Jenis Cuti/Izin" options={typeOptions} required error={errors.leave_type_id ?? problemFor("leave_type_id")} />
                    <div className="grid gap-4 sm:grid-cols-2">
                        <DatePickerForm control={control} name="start_date" label="Mulai" required error={errors.start_date ?? problemFor("start_date")} />
                        <DatePickerForm control={control} name="end_date" label="Sampai" error={errors.end_date} />
                    </div>
                    {showPart && (
                        <RadioField label="Bagian Hari" idPrefix="part" value={values.day_part || "FULL"} options={PART_OPTIONS} onChange={(value) => setValue("day_part", value)} disabled={disabled} />
                    )}
                </>
            ) : values.kind === "ATTENDANCE" ? (
                <>
                    <SelectForm control={control} name="attendance_kind" label="Jenis Perbaikan" options={attendanceOptions} required error={errors.attendance_kind} />
                    <DatePickerForm control={control} name="work_date" label="Tanggal" required error={errors.work_date ?? problemFor("work_date")} />
                    {(askIn || askOut) && (
                        <div className="grid gap-4 sm:grid-cols-2">
                            {askIn && <TimeInputForm control={control} name="proposed_in" label="Jam Masuk" required={values.attendance_kind === "FORGOT_CLOCK_IN"} error={errors.proposed_in} />}
                            {askOut && <TimeInputForm control={control} name="proposed_out" label="Jam Pulang" required={values.attendance_kind === "FORGOT_CLOCK_OUT"} error={errors.proposed_out} />}
                        </div>
                    )}
                    {(askIn || askOut) && (
                        <p className="text-xs text-muted-foreground">
                            {timeZone ? `Jam mengikuti zona waktu lokasi kerja (${timeZone}).` : "Zona waktu lokasi kerja pada tanggal ini sedang dimuat. Tunggu sebentar atau muat ulang halaman ini."}
                        </p>
                    )}
                </>
            ) : (
                <>
                    <DatePickerForm control={control} name="work_date" label="Tanggal" required error={errors.work_date ?? problemFor("work_date")} />
                    <RadioField label="Perubahan" idPrefix="change" value={values.change_kind} options={CHANGE_OPTIONS} onChange={(value) => setValue("change_kind", value)} disabled={disabled} />
                    {errors.change_kind?.message ? (
                        <p role="alert" className="text-xs text-destructive">
                            {errors.change_kind.message}
                        </p>
                    ) : null}
                    {values.change_kind === "CUSTOM_HOURS" && (
                        <div className="grid gap-4 sm:grid-cols-2">
                            <TimeInputForm control={control} name="custom_start" label="Jam Masuk" required error={errors.custom_start} />
                            <TimeInputForm control={control} name="custom_end" label="Jam Pulang" required error={errors.custom_end} />
                        </div>
                    )}
                </>
            )}
            <TextareaForm control={control} name="reason" label="Alasan" rows={3} maxLength={1000} error={errors.reason} />
        </div>
    );
}
