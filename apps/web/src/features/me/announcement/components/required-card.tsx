import { Link } from "@tanstack/react-router";
import { ChevronRight, Megaphone } from "lucide-react";
import { Badge } from "@/components/ui/badge";
import { Skeleton } from "@/components/ui/skeleton";
import { REQUIRED_CARD_TAKE } from "../announcement.queries";
import { dueDateLabel } from "../announcement.format";
import { useRequiredAnnouncements } from "../use.announcement";

/**
 * The home card "Pengumuman Wajib Dibaca" in the card slot of `/me/home` (announcement BR29, AC54). It reads one fetch:
 * `filter=pending`, `take=5`. The title badge comes from that fetch only: "5+" when `next_cursor` is not null (at
 * least six, never the total), otherwise the number of returned rows. The card always shows (AC58): without a pending row
 * it has a placeholder, and a failed fetch says so in the same place. The card shows no body text.
 */
export function RequiredCard() {
    const { data, isLoading, isError } = useRequiredAnnouncements();

    if (isLoading) return <Skeleton data-testid="required-card-skeleton" className="h-24 w-full" />;

    const rows = isError || !data ? [] : data.items.slice(0, REQUIRED_CARD_TAKE);
    const badge = data?.next_cursor ? `${REQUIRED_CARD_TAKE}+` : String(rows.length);

    return (
        <section aria-labelledby="required-card-title" className="flex flex-col gap-2.5">
            <div className="flex flex-wrap items-center justify-between gap-x-1.5">
                <div className="flex min-w-0 flex-wrap items-center gap-1.5">
                    <h2 id="required-card-title" className="text-base font-semibold tracking-tight text-foreground">
                        {rows.length > 0 ? "Pengumuman Wajib Dibaca" : "Pengumuman"}
                    </h2>
                    {rows.length > 0 && (
                        <Badge variant="default" className="tabular-nums" data-testid="required-card-badge">
                            {badge}
                        </Badge>
                    )}
                </div>
                <Link
                    to="/me/announcements"
                    className="flex min-h-11 shrink-0 items-center rounded-md text-sm font-medium text-primary underline-offset-2 hover:underline focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring"
                >
                    Lihat semua
                </Link>
            </div>
            {rows.length === 0 ? (
                <div className="flex flex-col items-center gap-2 rounded-md bg-card px-4 py-6 text-center text-sm text-muted-foreground shadow-card">
                    <Megaphone className="size-6" aria-hidden="true" />
                    <p>{isError || !data ? "Pengumuman gagal dimuat." : "Tidak ada pengumuman yang perlu dikonfirmasi."}</p>
                </div>
            ) : (
                <ul className="flex flex-col divide-y divide-border rounded-md bg-card shadow-card">
                    {rows.map((row) => (
                        <li key={row.id}>
                            <Link
                                to="/me/announcements/$id"
                                params={{ id: row.id }}
                                className="flex min-h-14 items-center gap-3 rounded-md p-4 text-sm active:bg-accent focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring"
                            >
                                <span className="flex min-w-0 flex-1 flex-col gap-1">
                                    <span className="font-semibold break-words text-foreground">{row.title}</span>
                                    {(row.due_date !== null || row.overdue) && (
                                        <span className="flex flex-wrap items-center gap-2 text-sm text-muted-foreground">
                                            {row.due_date !== null && <span>Tenggat {dueDateLabel(row.due_date)}</span>}
                                            {row.overdue && <Badge variant="destructive">Lewat Tenggat</Badge>}
                                        </span>
                                    )}
                                </span>
                                <ChevronRight className="size-4 shrink-0 text-muted-foreground" aria-hidden="true" />
                            </Link>
                        </li>
                    ))}
                </ul>
            )}
        </section>
    );
}
