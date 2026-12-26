import { Link } from "@tanstack/react-router";
import { TableLoadError } from "@/components/table-load-error";
import { Button } from "@/components/ui/button";
import { Skeleton } from "@/components/ui/skeleton";
import { ApiClientError } from "@/lib/api-error";
import { useMyPermohonanRequest } from "../use.permohonan";
import { PermohonanCreateForm } from "./permohonan-create-form";

/**
 * `/me/permohonan/baru`. With `?ulang=<id>` the page first reads the rejected request and starts the form from it (BR9). A
 * request that is missing, not rejected, or of a kind this form does not create gives a message, never an empty form that
 * would send a wrong `previous_request_id` (the API refuses it with 422 `RESUBMIT_INVALID` anyway).
 */
export function PermohonanCreatePage({ ulang }: { ulang: string | undefined }) {
    const previous = useMyPermohonanRequest(ulang);
    if (!ulang) return <PermohonanCreateForm previousRequest={null} />;
    if (previous.isLoading) return <Skeleton className="h-96 w-full" />;
    // A network failure or a 500 is not an answer about eligibility: it offers a reload, not the final message (tofe-r1-s23-F3).
    const missing = previous.error instanceof ApiClientError && previous.error.status === 404;
    if (previous.isError && !missing) return <TableLoadError object="permohonan" onRetry={() => void previous.refetch()} />;
    if (missing || !previous.data || !previous.data.can_resubmit) {
        return (
            <div className="flex flex-col items-center gap-3 py-10 text-center">
                <p className="text-sm font-semibold">Permohonan ini tidak dapat diajukan ulang.</p>
                <Button asChild variant="outline" size="sm">
                    <Link to="/me/permohonan">Kembali ke Permohonan</Link>
                </Button>
            </div>
        );
    }
    return <PermohonanCreateForm previousRequest={previous.data} />;
}
