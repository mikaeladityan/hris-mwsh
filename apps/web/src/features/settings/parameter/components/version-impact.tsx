import { Alert, AlertDescription } from "@/components/ui/alert";
import { Skeleton } from "@/components/ui/skeleton";
import type { QuerySettingsImpactDTO } from "@/lib/contract-types";
import { ImpactSummary } from "@/features/settings/components/impact-summary";
import { useParameterImpact } from "../use.parameter";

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
    return <ImpactSummary impact={impact.data} unit={unit} />;
}
