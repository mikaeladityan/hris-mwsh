import { Link } from "@tanstack/react-router";
import { Alert, AlertDescription } from "@/components/ui/alert";
import { Button } from "@/components/ui/button";
import { Skeleton } from "@/components/ui/skeleton";
import { usePermissions } from "@/features/auth/use.permissions";
import { useParameterVersionSlot } from "@/features/settings/parameter/use.parameter";
import { canSaveNameTidy } from "@/features/settings/settings-access";
import { PERMISSIONS } from "@/shared/permissions";
import { NAME_TIDY_KEY } from "../name-tidy.form";
import { NAME_TIDY_FORM_ERROR, NAME_TIDY_INFO, NAME_TIDY_TITLE } from "../name-tidy.labels";
import { useNameTidySummary } from "../use.name-tidy";
import { NameTidyForm } from "./name-tidy-form";
import { NameTidyReadOnly } from "./name-tidy-read-only";
import { NameTidySummaryCard } from "./name-tidy-summary";

/** Tab "Perapian Nama" of the Settings shell: the summary, the explanation, and the form or the read-only rules (`ui.md`). */
export function NameTidyPage() {
    const { has } = usePermissions();
    const summary = useNameTidySummary(has(PERMISSIONS.settings.read));
    const canSave = canSaveNameTidy(has);
    // The slot lives here: this component stays mounted when the summary or the detail read fails (FS12).
    const slot = useParameterVersionSlot();

    return (
        <div className="flex w-full flex-col gap-5">
            <header className="flex flex-wrap items-center justify-between gap-2">
                <h2 className="text-xl font-bold tracking-tight text-foreground">{NAME_TIDY_TITLE}</h2>
                <Link
                    to="/system-settings/parameters/$key"
                    params={{ key: NAME_TIDY_KEY }}
                    search={{ section: "versions" }}
                    className="text-sm text-muted-foreground hover:text-foreground"
                >
                    Lihat Riwayat Versi
                </Link>
            </header>
            <NameTidySummaryCard summary={summary} />
            <Alert>
                <AlertDescription>{NAME_TIDY_INFO}</AlertDescription>
            </Alert>
            <FormRegion summary={summary} canSave={canSave} slot={slot} />
        </div>
    );
}

function FormRegion({
    summary,
    canSave,
    slot,
}: {
    summary: ReturnType<typeof useNameTidySummary>;
    canSave: boolean;
    slot: ReturnType<typeof useParameterVersionSlot>;
}) {
    if (summary.isLoading) return <Skeleton className="h-72 w-full" />;
    // A failed re-read keeps the last data: the form stays mounted with its draft, and the summary shows the error.
    if (!summary.data) {
        return (
            <Alert variant="destructive">
                <AlertDescription className="flex flex-wrap items-center gap-3">
                    <span>{NAME_TIDY_FORM_ERROR}</span>
                    <Button type="button" variant="outline" size="sm" onClick={() => void summary.refetch()}>
                        Coba Lagi
                    </Button>
                </AlertDescription>
            </Alert>
        );
    }
    return canSave ? <NameTidyForm current={summary.data.current} slot={slot} /> : <NameTidyReadOnly current={summary.data.current} />;
}
