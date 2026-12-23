import { Link } from "@tanstack/react-router";
import { Badge } from "@/components/ui/badge";
import { Skeleton } from "@/components/ui/skeleton";
import { REQUIRED_CARD_TAKE } from "../announcement.queries";
import { dueDateLabel } from "../announcement.format";
import { useRequiredAnnouncements } from "../use.announcement";

/**
 * The home card "Pengumuman Wajib Dibaca" in the card slot of `/me/schedule` (announcement BR29, AC54). It reads one fetch:
 * `filter=pending`, `take=5`. The title badge comes from that fetch only: "5+" when `next_cursor` is not null (at
 * least six, never the total), otherwise the number of returned rows. No pending row or a failed fetch renders
 * nothing, so the landing page stays usable. The card shows no body text.
 */
export function RequiredCard() {
    const { data, isLoading, isError } = useRequiredAnnouncements();

    if (isLoading) return <Skeleton data-testid="required-card-skeleton" className="h-24 w-full" />;
    if (isError || !data || data.items.length === 0) return null;

    const rows = data.items.slice(0, REQUIRED_CARD_TAKE);
    const badge = data.next_cursor !== null ? `${REQUIRED_CARD_TAKE}+` : String(rows.length);

    return (
        <section aria-labelledby="required-card-title" className="flex flex-col gap-2 rounded-md border border-border bg-background px-3 py-3">
            <div className="flex items-center justify-between gap-2">
                <h2 id="required-card-title" className="text-sm font-semibold text-foreground">
                    Pengumuman Wajib Dibaca
                </h2>
                <Badge variant="default" data-testid="required-card-badge">
                    {badge}
                </Badge>
            </div>
            <ul className="flex flex-col divide-y divide-border">
                {rows.map((row) => (
                    <li key={row.id}>
                        <Link
                            to="/me/announcements/$id"
                            params={{ id: row.id }}
                            className="flex flex-col gap-1 py-2 text-sm hover:text-primary focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring"
                        >
                            <span className="font-medium text-foreground">{row.title}</span>
                            {(row.due_date !== null || row.overdue) && (
                                <span className="flex flex-wrap items-center gap-2 text-xs text-muted-foreground">
                                    {row.due_date !== null && <span>Tenggat {dueDateLabel(row.due_date)}</span>}
                                    {row.overdue && <Badge variant="destructive">Lewat Tenggat</Badge>}
                                </span>
                            )}
                        </Link>
                    </li>
                ))}
            </ul>
            <Link to="/me/announcements" className="self-end text-xs font-medium text-primary underline-offset-2 hover:underline">
                Lihat semua
            </Link>
        </section>
    );
}
