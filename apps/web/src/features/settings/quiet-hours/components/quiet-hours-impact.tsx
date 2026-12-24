import { Alert, AlertDescription } from "@/components/ui/alert";
import { Skeleton } from "@/components/ui/skeleton";
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from "@/components/ui/table";
import { formatCalendarDate } from "@/lib/utils";
import { formatQuietHoursSummary, parseQuietHoursValue } from "../quiet-hours.labels";
import { useQuietHoursImpact } from "../use.quiet-hours";

const CHANGE_LABELS = { ended: "Diakhiri", replaced: "Diganti" } as const;

/** Section "Dampak": the versions that the change ends or replaces. The global scope has no account count. Not a gate (DS-O04). */
export function QuietHoursImpact({ effectiveFrom }: { effectiveFrom: string | null }) {
    const impact = useQuietHoursImpact(effectiveFrom);
    return (
        <section aria-labelledby="quiet-hours-impact-heading" className="flex flex-col gap-3 rounded-md border border-border bg-card p-4">
            <h3 id="quiet-hours-impact-heading" className="text-sm font-semibold text-foreground">
                Dampak
            </h3>
            <ImpactBody effectiveFrom={effectiveFrom} impact={impact} />
        </section>
    );
}

function ImpactBody({ effectiveFrom, impact }: { effectiveFrom: string | null; impact: ReturnType<typeof useQuietHoursImpact> }) {
    if (!effectiveFrom) return <p className="text-sm text-muted-foreground">Isi Berlaku Mulai untuk melihat dampak.</p>;
    if (impact.isLoading) return <Skeleton className="h-16 w-full" />;
    if (impact.isError || !impact.data) {
        return (
            <Alert variant="warning">
                <AlertDescription>Dampak gagal dimuat. Perubahan tetap bisa disimpan.</AlertDescription>
            </Alert>
        );
    }
    const affected = impact.data.affected_versions;
    if (affected.length === 0) return <p className="text-sm text-muted-foreground">Tidak ada versi yang diakhiri atau diganti.</p>;
    return (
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
                        <TableCell>{formatQuietHoursSummary(parseQuietHoursValue(version.value))}</TableCell>
                        <TableCell>{CHANGE_LABELS[version.change]}</TableCell>
                    </TableRow>
                ))}
            </TableBody>
        </Table>
    );
}
