import type { ScheduleBoardEmployeeDTO, ScheduleFindingDTO } from "@/lib/contract-types";
import { formatCalendarDate } from "@/lib/utils";

interface Props {
    findings: readonly ScheduleFindingDTO[];
    employees: readonly Pick<ScheduleBoardEmployeeDTO, "id" | "name">[];
}

const GROUPS = [
    { severity: "BLOCK", title: "Harus Diperbaiki" },
    { severity: "WARN", title: "Perlu Dicek" },
] as const;

/** `Masalah Jadwal`: the rule in words, the employee, and the date, in two groups. A warning never blocks the save (ui.md → Findings panel). */
export function RosterFindings({ findings, employees }: Props) {
    const nameOf = (id: string | null | undefined) => employees.find((employee) => employee.id === id)?.name ?? "Karyawan";
    return (
        <section aria-label="Masalah Jadwal" className="space-y-3">
            <h2 className="text-sm font-bold text-foreground">Masalah Jadwal</h2>
            {findings.length === 0 && <p className="text-sm text-muted-foreground">Tidak ada masalah pada jadwal yang tersimpan.</p>}
            {GROUPS.map(({ severity, title }) => {
                const items = findings.filter((finding) => finding.severity === severity);
                if (items.length === 0) return null;
                return (
                    <div key={severity} data-testid={`findings-${severity}`} className="space-y-1">
                        <h3 className="text-xs font-bold uppercase text-muted-foreground">{`${title} (${items.length})`}</h3>
                        <ul className="space-y-1">
                            {items.map((finding, index) => (
                                <li key={`${finding.rule_code}-${finding.employee_id}-${finding.work_date}-${index}`} className="text-sm text-foreground">
                                    <span className="font-medium">{nameOf(finding.employee_id)}</span>
                                    {finding.work_date ? `, ${formatCalendarDate(new Date(`${finding.work_date}T00:00:00Z`))}` : ""}
                                    {`: ${finding.message}`}
                                </li>
                            ))}
                        </ul>
                    </div>
                );
            })}
        </section>
    );
}
