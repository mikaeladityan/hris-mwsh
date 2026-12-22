import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from "@/components/ui/table";
import type { ResponseSettingsImpactDTO } from "@/lib/contract-types";
import { formatCalendarDate, formatNumber } from "@/lib/utils";
import { formatParameterValue } from "../parameter/parameter-value";

const CHANGE_LABELS = { ended: "Diakhiri", replaced: "Diganti" } as const;

/** The body of a "Dampak" section: the account count and the versions that the change ends or replaces (BR33). */
export function ImpactSummary({ impact, unit }: { impact: ResponseSettingsImpactDTO; unit: string | null }) {
    const { account_count: accounts, affected_versions: affected } = impact;
    return (
        <div className="flex flex-col gap-3">
            <p className="text-sm text-foreground">
                {accounts === null ? (
                    "Jumlah karyawan tersedia setelah modul Data Karyawan dibuat"
                ) : (
                    <span className="font-bold tabular-nums">{`${formatNumber(accounts)} akun`}</span>
                )}
            </p>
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
