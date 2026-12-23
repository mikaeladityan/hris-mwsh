import { useWatch, type FieldErrors, type UseFormReturn } from "react-hook-form";
import { Button } from "@/components/ui/button";
import { DatePickerForm } from "@/components/ui/form/date-picker";
import { InputForm } from "@/components/ui/form/input";
import { MultiSelectForm } from "@/components/ui/form/multi.select";
import { SelectForm, type Option } from "@/components/ui/form/select";
import type { ResponseCalendarEntryDTO } from "@/lib/contract-types";
import { formatCalendarDate } from "@/lib/utils";
import { CALENDAR_EFFECT_LABELS, CHANGE_ACTION_LABELS } from "../calendar.labels";
import { FIELDS_BY_ACTION, ITEM_FIELDS, type ChangeFormValues, type ChangeItemValues } from "../calendar-change-form";

type Action = ChangeItemValues["action"];

// Order of ui.md → Item table: Tambah, Pindah, Ubah, Hapus.
const ACTION_OPTIONS: Option[] = (["ADD", "MOVE", "CHANGE", "REMOVE"] as const).map((value) => ({ value, label: CHANGE_ACTION_LABELS[value] }));
const EFFECT_OPTIONS: Option[] = (["OFF", "WORK", "HALF"] as const).map((value) => ({ value, label: CALENDAR_EFFECT_LABELS[value] }));

type Props = {
    index: number;
    form: UseFormReturn<ChangeFormValues>;
    /** The live entries of the chosen calendar: the targets of Pindah, Ubah, and Hapus. */
    entries: ResponseCalendarEntryDTO[];
    dayTypeOptions: Option[];
    employeeTypeOptions: Option[];
    errors: FieldErrors<ChangeFormValues>["items"];
    canRemove: boolean;
    onRemove: () => void;
};

/** The label of a target entry in its select: the date and the name. */
export const entryOptionLabel = (entry: ResponseCalendarEntryDTO) => `${formatCalendarDate(new Date(entry.entry_date))} · ${entry.name}`;

/** Read-only attributes of the target entry. A MOVE keeps them and changes only the date (BR38). */
function KeptValues({ entry }: { entry: ResponseCalendarEntryDTO }) {
    return (
        <dl className="grid gap-2 text-sm sm:col-span-2 sm:grid-cols-3">
            <div>
                <dt className="text-[10px] font-extrabold uppercase text-muted-foreground">Efek</dt>
                <dd className="text-foreground">{CALENDAR_EFFECT_LABELS[entry.effect]}</dd>
            </div>
            <div>
                <dt className="text-[10px] font-extrabold uppercase text-muted-foreground">Jenis</dt>
                <dd className="text-foreground">{entry.day_type.name}</dd>
            </div>
            <div>
                <dt className="text-[10px] font-extrabold uppercase text-muted-foreground">Nama</dt>
                <dd className="text-foreground">{entry.name}</dd>
            </div>
        </dl>
    );
}

/**
 * One line item of the request (calendar/ui.md → Page `/calendar/changes/new`). The row shows only the fields that its
 * action allows (C-AC62): Tambah, Ubah, Pindah, Hapus. Half-day times show only for the effect "Setengah Hari" (C-AC43).
 */
export function ChangeItemRow({ index, form, entries, dayTypeOptions, employeeTypeOptions, errors, canRemove, onRemove }: Props) {
    const { control, setValue } = form;
    const action: Action = useWatch({ control, name: `items.${index}.action` }) ?? "ADD";
    const effect = useWatch({ control, name: `items.${index}.effect` });
    const entryId = useWatch({ control, name: `items.${index}.entry_id` });
    const row = errors?.[index];
    const shows = (field: (typeof ITEM_FIELDS)[number]) => (FIELDS_BY_ACTION[action] as readonly string[]).includes(field);
    const entryOptions: Option[] = entries.map((entry) => ({ value: entry.id, label: entryOptionLabel(entry) }));
    const target = entries.find((entry) => entry.id === entryId);
    const showsAttributes = shows("effect");

    // A changed action drops the fields it forbids; the API answers 422 for a forbidden field (BR38).
    const changeAction = (next: string) => {
        const allowed = FIELDS_BY_ACTION[next as Action] as readonly string[];
        for (const field of ITEM_FIELDS) if (!allowed.includes(field)) setValue(`items.${index}.${field}`, undefined, { shouldDirty: true });
    };
    // Times belong to the half day only (BR28).
    const changeEffect = (next: string) => {
        if (next !== "HALF") {
            setValue(`items.${index}.work_from`, undefined, { shouldDirty: true });
            setValue(`items.${index}.work_until`, undefined, { shouldDirty: true });
        }
    };

    return (
        <li role="group" aria-label={`Baris ${index + 1}`} className="space-y-3 rounded-md border border-border p-4">
            <div className="flex items-center justify-between gap-2">
                <span className="text-xs font-bold uppercase text-muted-foreground">Baris {index + 1}</span>
                <Button type="button" variant="ghost" size="sm" onClick={onRemove} disabled={!canRemove}>
                    Hapus Baris
                </Button>
            </div>
            <div className="grid gap-4 sm:grid-cols-2 lg:grid-cols-3">
                <SelectForm control={control} name={`items.${index}.action`} label="Aksi" required options={ACTION_OPTIONS} onValueChange={changeAction} error={row?.action} />
                {shows("entry_id") && (
                    <SelectForm
                        control={control}
                        name={`items.${index}.entry_id`}
                        label="Hari"
                        required
                        placeholder="Pilih hari"
                        options={entryOptions}
                        canSearching
                        error={row?.entry_id}
                    />
                )}
                {shows("entry_date") && (
                    <DatePickerForm
                        control={control}
                        name={`items.${index}.entry_date`}
                        label={action === "MOVE" ? "Tanggal Baru" : "Tanggal"}
                        required
                        error={row?.entry_date}
                    />
                )}
                {showsAttributes && (
                    <>
                        <SelectForm
                            control={control}
                            name={`items.${index}.effect`}
                            label="Efek"
                            required={action === "ADD"}
                            placeholder={action === "CHANGE" ? "Tidak diubah" : "Pilih efek"}
                            options={EFFECT_OPTIONS}
                            onValueChange={changeEffect}
                            error={row?.effect}
                        />
                        <SelectForm
                            control={control}
                            name={`items.${index}.day_type_id`}
                            label="Jenis"
                            required={action === "ADD"}
                            placeholder={action === "CHANGE" ? "Tidak diubah" : "Pilih jenis hari"}
                            options={dayTypeOptions}
                            canSearching
                            error={row?.day_type_id}
                        />
                        <InputForm control={control} name={`items.${index}.name`} label="Nama" required={action === "ADD"} maxLength={100} error={row?.name} />
                        <MultiSelectForm
                            control={control}
                            name={`items.${index}.employee_type_ids`}
                            label="Berlaku Untuk"
                            placeholder="Semua"
                            options={employeeTypeOptions}
                            error={row?.employee_type_ids as { message?: string } | undefined}
                        />
                    </>
                )}
                {shows("work_from") && effect === "HALF" && (
                    <>
                        <InputForm control={control} name={`items.${index}.work_from`} label="Jam Mulai" placeholder="08:00" maxLength={5} error={row?.work_from} />
                        <InputForm control={control} name={`items.${index}.work_until`} label="Jam Selesai" placeholder="12:00" maxLength={5} error={row?.work_until} />
                    </>
                )}
                {action === "MOVE" && target && <KeptValues entry={target} />}
            </div>
        </li>
    );
}
