import { useAtomValue } from "jotai";
import { AlertTriangle, FileQuestion } from "lucide-react";
import { Link } from "@tanstack/react-router";
import { usePageTitle } from "@/components/providers/page-title";
import { Alert, AlertDescription } from "@/components/ui/alert";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Skeleton } from "@/components/ui/skeleton";
import { isActAsAtom } from "@/features/auth/auth.store";
import { apiErrorCode, ApiClientError } from "@/lib/api-error";
import { MarkdownLite } from "@/lib/markdown-lite";
import { dueDateLabel, publishedLabel } from "../announcement.format";
import { useActionAcknowledgeAnnouncement, useOwnAnnouncement } from "../use.announcement";
import { AcknowledgeButton } from "./acknowledge-button";

interface OwnAnnouncementDetailProps {
    id: string;
}

const STALE_NOTICE = "Pengumuman ini sudah diperbarui. Muat ulang untuk membaca versi terbaru.";

/**
 * `/me/announcements/$id` of the employee shell (announcement ui.md → My announcement, AC24 to AC28, AC31, AC45, AC53).
 * The body renders through `markdown-lite`: it never sets inner HTML (BR28). The acknowledgement sends the version
 * and the hash of the response that the screen shows, so a stale tab gets a 409 and never confirms a text it did not read.
 */
export function OwnAnnouncementDetail({ id }: OwnAnnouncementDetailProps) {
    usePageTitle("Pengumuman");
    const isActAs = useAtomValue(isActAsAtom);
    const { data, isLoading, error, refetch } = useOwnAnnouncement(id);
    const acknowledge = useActionAcknowledgeAnnouncement();

    if (isLoading) {
        return (
            <div data-testid="own-announcement-detail-skeleton" className="attendance-surface flex flex-col gap-3 rounded-md bg-card p-4 shadow-card">
                <Skeleton className="h-6 w-2/3" />
                <Skeleton className="h-4 w-1/2" />
                <Skeleton className="h-32 w-full" />
            </div>
        );
    }

    // A foreign row, an unknown id, and an account with no employee answer the same 404 (AC32).
    if (error instanceof ApiClientError && error.status === 404) {
        return (
            <div className="flex flex-col items-center gap-3 py-10 text-center">
                <FileQuestion className="size-6 text-muted-foreground" aria-hidden="true" />
                <p className="text-sm font-semibold">Pengumuman tidak ditemukan.</p>
                <Button asChild variant="outline" size="sm">
                    <Link to="/me/announcements">Kembali ke Pengumuman</Link>
                </Button>
            </div>
        );
    }

    if (error || !data) {
        return (
            <div className="flex flex-col items-center gap-3 py-10 text-center">
                <AlertTriangle className="size-6 text-destructive" aria-hidden="true" />
                <p className="text-sm font-semibold">Pengumuman gagal dimuat.</p>
                <Button variant="outline" size="sm" onClick={() => void refetch()}>
                    Muat lagi
                </Button>
            </div>
        );
    }

    const stale = apiErrorCode(acknowledge.error) === "VERSION_NOT_CURRENT";
    const acknowledged = data.acknowledged_at !== null;
    // AC27: no button for an expired version or one that needs no acknowledgement. AC31: none in act-as.
    const canAcknowledge = data.ack_required && data.status === "PUBLISHED" && data.pending && !acknowledged && !isActAs && !acknowledge.isSuccess;

    const reload = () => {
        acknowledge.reset();
        void refetch();
    };

    return (
        <article className="attendance-surface flex min-h-full flex-col gap-4">
            <header className="flex flex-col gap-2 rounded-md bg-card p-4 shadow-card">
                <h2 className="text-lg leading-snug font-semibold break-words">{data.title}</h2>
                <p className="text-xs text-muted-foreground">
                    Versi {data.version_number} | Diterbitkan {publishedLabel(data.published_at)}
                    {data.due_date !== null && <> | Tenggat {dueDateLabel(data.due_date)}</>}
                </p>
                <div className="flex flex-wrap items-center gap-2">
                    {data.status === "EXPIRED" && <Badge variant="outline">Berakhir</Badge>}
                    {data.overdue && <Badge variant="destructive">Lewat Tenggat</Badge>}
                    {(acknowledged || acknowledge.isSuccess) && <Badge variant="secondary">Sudah Dikonfirmasi</Badge>}
                    {data.pending && !acknowledge.isSuccess && <Badge variant="default">Perlu Konfirmasi</Badge>}
                </div>
                {acknowledged && data.acknowledged_at !== null && (
                    <p className="text-xs text-muted-foreground">Dikonfirmasi pada {publishedLabel(data.acknowledged_at)}</p>
                )}
            </header>

            {stale && (
                <Alert variant="warning" role="alert">
                    <AlertTriangle aria-hidden="true" />
                    <AlertDescription>
                        <p>{STALE_NOTICE}</p>
                        <Button type="button" variant="outline" size="sm" className="mt-2" onClick={reload}>
                            Muat Ulang
                        </Button>
                    </AlertDescription>
                </Alert>
            )}

            <div className="rounded-md bg-card p-4 shadow-card">
                <MarkdownLite text={data.body} />
            </div>

            {canAcknowledge && !stale && (
                <AcknowledgeButton
                    busy={acknowledge.isPending}
                    onAcknowledge={() =>
                        acknowledge.mutate({ id, version_id: data.version_id, content_hash: data.content_hash })
                    }
                />
            )}
        </article>
    );
}
