import { Link } from "@tanstack/react-router";
import { QUIET_HOURS_KEY } from "@hris/shared/settings/quiet-hours.schema";
import { Alert, AlertDescription } from "@/components/ui/alert";
import { Button } from "@/components/ui/button";
import { Skeleton } from "@/components/ui/skeleton";
import { usePermissions } from "@/features/auth/use.permissions";
import { useParameterVersionSlot, type VersionSlot } from "@/features/settings/parameter/use.parameter";
import { canSaveQuietHours } from "@/features/settings/settings-access";
import { PERMISSIONS } from "@/shared/permissions";
import { useQuietHoursSummary } from "../use.quiet-hours";
import { QuietHoursForm } from "./quiet-hours-form";
import { QuietHoursReadOnly } from "./quiet-hours-read-only";
import { QuietHoursSummaryCard } from "./quiet-hours-summary";

/** Tab "Jam Tenang" of the Settings shell: the summary, the explanation, and the form or the read-only value (`ui.md`). */
export function QuietHoursPage() {
    const { has } = usePermissions();
    const summary = useQuietHoursSummary(has(PERMISSIONS.settings.read));
    const canSave = canSaveQuietHours(has);
    // The slot lives here: this component stays mounted when the summary or the detail read fails (FS12).
    const slot = useParameterVersionSlot();

    return (
        <div className="flex w-full flex-col gap-5">
            <header className="flex flex-wrap items-center justify-between gap-2">
                <h2 className="text-xl font-bold tracking-tight text-foreground">Jam Tenang Notifikasi</h2>
                <Link
                    to="/system-settings/parameters/$key"
                    params={{ key: QUIET_HOURS_KEY }}
                    search={{ section: "versions" }}
                    className="text-sm text-muted-foreground hover:text-foreground"
                >
                    Lihat Riwayat Versi
                </Link>
            </header>
            <QuietHoursSummaryCard summary={summary} />
            <Alert>
                <AlertDescription>
                    Push yang jatuh pada jam tenang ditunda sampai jam tenang selesai. Jika jam tenang berakhir tepat pada atau setelah batas waktu
                    pengiriman, push tidak dikirim. Notifikasi di lonceng tetap masuk.
                </AlertDescription>
            </Alert>
            <FormRegion summary={summary} canSave={canSave} slot={slot} />
        </div>
    );
}

function FormRegion({ summary, canSave, slot }: { summary: ReturnType<typeof useQuietHoursSummary>; canSave: boolean; slot: VersionSlot }) {
    if (summary.isLoading) return <Skeleton className="h-72 w-full" />;
    if (summary.isError || !summary.data) {
        return (
            <Alert variant="destructive">
                <AlertDescription className="flex flex-wrap items-center gap-3">
                    <span>Form gagal dimuat.</span>
                    <Button type="button" variant="outline" size="sm" onClick={() => void summary.refetch()}>
                        Coba Lagi
                    </Button>
                </AlertDescription>
            </Alert>
        );
    }
    return canSave ? <QuietHoursForm current={summary.data.current} slot={slot} /> : <QuietHoursReadOnly current={summary.data.current} />;
}
