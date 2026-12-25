import { useEffect } from "react";
import { Link, useNavigate } from "@tanstack/react-router";
import { Can } from "@/components/auth/can";
import { ImportProgress } from "@/components/import/import-progress";
import { usePageTitle } from "@/components/providers/page-title";
import { Alert, AlertDescription } from "@/components/ui/alert";
import { Button } from "@/components/ui/button";
import { Card, CardContent } from "@/components/ui/card";
import { ApiClientError } from "@/lib/api-error";
import { PERMISSIONS } from "@/shared/permissions";
import { LEAVE_IMPORT_FAILED_TEXT, LEAVE_IMPORT_MESSAGES } from "../leave.import.messages";
import { useLeaveImportStatus } from "../use.leave";

interface Props {
    importId: string;
}

/**
 * `/cuti/penyesuaian/$importId`: progress and result of one upload (leave ui.md → Upload wizard, AC23). It polls every second
 * while the run is queued or active. A 404 means an unknown, previewed, or foreign run (BR18): the page returns to the wizard.
 * A failed run keeps the rows that were saved, so the text says so (States).
 */
export function LeaveImportStatus({ importId }: Props) {
    usePageTitle("Hasil Penyesuaian");
    const navigate = useNavigate();
    const status = useLeaveImportStatus(importId);
    const notFound = status.error instanceof ApiClientError && status.error.status === 404;
    useEffect(() => {
        if (notFound) void navigate({ to: "/cuti/penyesuaian/unggah", replace: true });
    }, [notFound, navigate]);

    const failed = status.data?.state === "failed";
    const final = failed || status.data?.state === "completed";

    return (
        <div className="flex w-full flex-col gap-5">
            <h1 className="text-xl font-bold text-foreground">{final ? "Hasil Penyesuaian" : "Penyesuaian Berjalan"}</h1>
            <Card>
                <CardContent className="flex flex-col gap-4">
                    {failed ? (
                        <Alert variant="destructive">
                            <AlertDescription>{LEAVE_IMPORT_FAILED_TEXT}</AlertDescription>
                        </Alert>
                    ) : (
                        <ImportProgress
                            status={status.data}
                            isError={status.isError && !notFound}
                            onRetryStatus={() => void status.refetch()}
                            messages={LEAVE_IMPORT_MESSAGES}
                        />
                    )}
                    <div className="flex flex-col-reverse gap-2 sm:flex-row sm:items-center sm:justify-between">
                        <Button asChild variant="outline">
                            <Link to="/cuti/penyesuaian" search={{ page: 1 }}>
                                Lihat Riwayat Unggah
                            </Link>
                        </Button>
                        {final ? (
                            // The balance list needs `leave:balance:read`; the status page needs `leave:balance:adjust` only (AC23).
                            <Can perm={PERMISSIONS.leave.balanceRead}>
                            <Button asChild>
                                <Link to="/cuti/saldo" search={{ page: 1 }}>
                                    Lihat Saldo Cuti
                                </Link>
                            </Button>
                            </Can>
                        ) : null}
                    </div>
                </CardContent>
            </Card>
        </div>
    );
}
