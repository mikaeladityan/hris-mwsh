import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from "@/components/ui/table";
import type { ResponseSettingsImpactDTO } from "@/lib/contract-types";
import { formatCalendarDate, formatNumber } from "@/lib/utils";
import { formatParameterValue } from "../parameter/parameter-value";

const CHANGE_LABELS = { ended: "Diakhiri", replaced: "Diganti" } as const;

/**
 * The body of a "Dampak" section: the counts and the versions that the change ends or replaces (BR33). A division or
 * position scope counts accounts; a company, location, employee type, or employee scope counts employees (E-AC30).
 * A scope with neither count shows a note. Zero is a count.
 */
export function ImpactSummary({ impact, unit }: { impact: ResponseSettingsImpactDTO; unit: string | null }) {
    const { account_count: accounts, employee_count: employees, affected_versions: affected } = impact;
    const counts = [
        ...(accounts === null || accounts === undefined ? [] : [`${formatNumber(accounts)} akun`]),
        ...(employees === null || employees === undefined ? [] : [`${formatNumber(employees)} karyawan`]),
    ];
    return (
        <div className="flex flex-col gap-3">
            {counts.length === 0 ? (
                <p className="text-sm text-foreground">Jumlah tidak tersedia untuk level ini</p>
            ) : (
                <ul className="flex flex-wrap gap-x-6 gap-y-1">
                    {counts.map((count) => (
                        <li key={count} className="text-sm font-bold tabular-nums text-foreground">
                            {count}
                        </li>
                    ))}
                </ul>
            )}
            {affected.length === 0 ? (
                <p className="text-sm text-muted-foreground">Tidak ada versi yang diakhiri atau diganti.</p>
            ) : (
                <Table>
                    <TableHeader>
                        <TableRow>
                            <TableHead>Berlaku Mulai</TableHead>
                            <TableHead>Berlaku Sampai</TableHead>
                            <TableHead>Nilai</TableHead>
                            <TableHead>Perubahan</TableHead>
                        </TableRow>
                    </TableHeader>
                    <TableBody>
                        {affected.map((version) => (
                            <TableRow key={version.version_id}>
                                <TableCell>{formatCalendarDate(new Date(version.effective_from))}</TableCell>
                                <TableCell>{version.effective_to ? formatCalendarDate(new Date(version.effective_to)) : "Tanpa batas"}</TableCell>
                                <TableCell>{formatParameterValue(version.value, unit)}</TableCell>
                                <TableCell>{CHANGE_LABELS[version.change]}</TableCell>
                            </TableRow>
                        ))}
                    </TableBody>
                </Table>
            )}
        </div>
    );
}
