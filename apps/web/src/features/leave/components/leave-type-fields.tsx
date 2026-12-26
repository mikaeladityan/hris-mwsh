import type { Control, FieldErrors } from "react-hook-form";
import { CheckboxForm } from "@/components/ui/form/checkbox";
import { InputForm } from "@/components/ui/form/input";
import { SelectForm, type Option } from "@/components/ui/form/select";
import type { LeaveTypeFormValues } from "../leave-type.values";
import { COUNT_BASIS_LABELS, DEDUCTS_LABELS, DOCUMENT_RULE_LABELS, ELIGIBLE_GENDER_LABELS } from "../leave.labels";

const toOptions = (labels: Record<string, string>): Option[] => Object.entries(labels).map(([value, label]) => ({ value, label }));
const DEDUCTS_OPTIONS = toOptions(DEDUCTS_LABELS);
const DOCUMENT_RULE_OPTIONS = toOptions(DOCUMENT_RULE_LABELS);
const COUNT_BASIS_OPTIONS = toOptions(COUNT_BASIS_LABELS);
const GENDER_OPTIONS = toOptions(ELIGIBLE_GENDER_LABELS);

interface Props {
    control: Control<LeaveTypeFormValues>;
    errors: FieldErrors<LeaveTypeFormValues>;
    /** Edit mode: the code is read only after the first save (BR12). */
    codeLocked: boolean;
}

/** The three groups of the type page (leave ui.md → Leave types; DS-F03): the type, the balance rules, and the document rules. */
export function LeaveTypeFields({ control, errors, codeLocked }: Props) {
    return (
        <>
            <section className="space-y-4">
                <h2 className="text-sm font-bold text-foreground">Data Jenis</h2>
                <div className="grid gap-4 md:grid-cols-2">
                    <InputForm control={control} name="name" label="Nama" required maxLength={200} error={errors.name} />
                    <InputForm control={control} name="code" label="Kode" required maxLength={20} disabled={codeLocked} error={errors.code} />
                    <InputForm control={control} name="sort_order" label="Urutan" inputMode="numeric" maxLength={4} error={errors.sort_order} />
                </div>
                {codeLocked && <p className="text-xs text-muted-foreground">Kode tidak dapat diubah setelah disimpan.</p>}
            </section>

            <section className="space-y-4">
                <h2 className="text-sm font-bold text-foreground">Aturan Saldo</h2>
                <div className="grid gap-4 md:grid-cols-2">
                    <SelectForm control={control} name="deducts" label="Mengurangi Saldo" options={DEDUCTS_OPTIONS} required error={errors.deducts} />
                    <SelectForm control={control} name="count_basis" label="Hitung Hari Berdasarkan" options={COUNT_BASIS_OPTIONS} required error={errors.count_basis} />
                    <SelectForm control={control} name="eligible_gender" label="Khusus Gender" options={GENDER_OPTIONS} required error={errors.eligible_gender} />
                </div>
                <div className="flex flex-wrap gap-6">
                    <CheckboxForm control={control} name="paid" label="Berbayar" error={errors.paid} />
                    <CheckboxForm control={control} name="allows_half_day" label="Izinkan Setengah Hari" error={errors.allows_half_day} />
                </div>
            </section>

            <section className="space-y-4">
                <h2 className="text-sm font-bold text-foreground">Dokumen dan Absensi</h2>
                <div className="grid gap-4 md:grid-cols-2">
                    <SelectForm control={control} name="document_rule" label="Aturan Dokumen" options={DOCUMENT_RULE_OPTIONS} required error={errors.document_rule} />
                </div>
                <CheckboxForm control={control} name="excuses_attendance" label="Menjadi Alasan Absensi" error={errors.excuses_attendance} />
            </section>
        </>
    );
}
