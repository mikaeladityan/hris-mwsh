import type { QuietHoursValue } from "../quiet-hours.labels";

/** The view of an account without the save permission: the current value as text, no "Simpan" (AC93). */
export function QuietHoursReadOnly({ current }: { current: QuietHoursValue | null }) {
    if (!current) return null;
    const rows: [string, string][] = [
        ["Aktif", current.enabled ? "Ya" : "Tidak"],
        ["Mulai", current.start.replace(":", ".")],
        ["Selesai", current.end.replace(":", ".")],
        ["Zona Waktu", current.time_zone],
    ];
    return (
        <section aria-labelledby="quiet-hours-readonly-heading" className="flex flex-col gap-3 rounded-md border border-border bg-card p-4">
            <h3 id="quiet-hours-readonly-heading" className="text-sm font-semibold text-foreground">
                Nilai
            </h3>
            <dl className="grid gap-3 sm:grid-cols-2">
                {rows.map(([label, text]) => (
                    <div key={label} className="flex flex-col gap-0.5">
                        <dt className="text-[10px] font-extrabold uppercase text-muted-foreground">{label}</dt>
                        <dd className="text-sm text-foreground">{text}</dd>
                    </div>
                ))}
            </dl>
        </section>
    );
}
