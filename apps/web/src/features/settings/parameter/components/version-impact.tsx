import { Alert, AlertDescription } from "@/components/ui/alert";
import { Skeleton } from "@/components/ui/skeleton";
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from "@/components/ui/table";
import type { QuerySettingsImpactDTO } from "@/lib/contract-types";
import { formatCalendarDate, formatNumber } from "@/lib/utils";
import { useParameterImpact } from "../use.parameter";
import { formatParameterValue } from "../parameter-value";

const CHANGE_LABELS = { ended: "Diakhiri", replaced: "Diganti" } as const;

/** Section "Dampak": the versions that the change ends or replaces, and the account count (BR33). Not a gate (DS-O04). */
export function VersionImpact({ paramKey, query, unit }: { paramKey: string; query: QuerySettingsImpactDTO | null; unit: string | null }) {
    const impact = useParameterImpact(paramKey, query);
    return (
        <section aria-labelledby="impact-heading" className="flex flex-col gap-3 rounded-md border border-border bg-card p-4">
            <h3 id="impact-heading" className="text-sm font-semibold text-foreground">Dampak</h3>
            <ImpactBody query={query} impact={impact} unit={unit} />
        </section>
    );
}

function ImpactBody({ query, impact, unit }: { query: QuerySettingsImpactDTO | null; impact: ReturnType<typeof useParameterImpact>; unit: string | null }) {
    if (!query) {
        return <p className="text-sm text-muted-foreground">Isi Level, Target, dan Berlaku Mulai untuk melihat dampak.</p>;
    }
    if (impact.isLoading) return <Skeleton className="h-16 w-full" />;
    if (impact.isError || !impact.data) {
        return (
            <Alert variant="warning">
                <AlertDescription>Dampak gagal dimuat. Perubahan tetap bisa disimpan.</AlertDescription>
            </Alert>
        );
    }
    const { account_count: accounts, affected_versions: affected } = impact.data;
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
