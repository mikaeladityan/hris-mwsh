import { Link } from "@tanstack/react-router";
import type { ColumnDef } from "@tanstack/react-table";
import { Can } from "@/components/auth/can";
import { Button } from "@/components/ui/button";
import { StatusPill } from "@/components/ui/status-pill";
import { SortableHeader } from "@/components/ui/table/sortable";
import type { ResponseSchedulePatternListItemDTO } from "@/lib/contract-types";
import { formatCalendarDate } from "@/lib/utils";
import { PERMISSIONS } from "@/shared/permissions";
import { PATTERN_ACTIVE_LABELS, PATTERN_TYPE_LABELS } from "../schedule.labels";
import { canDuplicate } from "../work-hours.values";

interface Props {
    sortBy?: string;
    sortOrder?: "asc" | "desc";
    onSort: (key: string) => void;
    onToggleActive: (row: ResponseSchedulePatternListItemDTO) => void;
    /** The id of the row whose switch runs now. */
    pendingId?: string;
}

const plainHeader = (label: string) => <span className="text-[9px] font-black uppercase">{label}</span>;
const EMPTY = "—";
const ACTIVE_STYLES = {
    true: "border-success/25 bg-success/10 text-success",
    false: "border-border bg-muted text-muted-foreground",
} as const;

/** Columns of `/schedule/patterns` (schedule/ui.md): the name first and bold (DS-G02), the status after the type (DS-G03). */
export const PatternListColumns = ({ sortBy, sortOrder, onSort, onToggleActive, pendingId }: Props): ColumnDef<ResponseSchedulePatternListItemDTO>[] => {
    const sortable = (label: string, sortKey: string) => () => (
        <SortableHeader label={label} sortKey={sortKey} activeSortBy={sortBy} activeSortOrder={sortOrder} onSort={onSort} />
    );
    return [
        {
            id: "name",
            meta: { label: "Nama" },
            header: sortable("Nama", "name"),
            cell: ({ row }) => (
                <Link to="/schedule/patterns/$id" params={{ id: row.original.id }} className="text-sm font-bold text-foreground hover:underline">
                    {row.original.name}
                </Link>
            ),
        },
        {
            id: "pattern_type",
            meta: { label: "Tipe" },
            header: () => plainHeader("Tipe"),
            cell: ({ row }) => <span className="text-sm text-foreground">{PATTERN_TYPE_LABELS[row.original.pattern_type]}</span>,
        },
        {
            id: "company",
            meta: { label: "Perusahaan" },
            header: () => plainHeader("Perusahaan"),
            cell: ({ row }) => <span className="text-sm text-foreground">{row.original.company.name}</span>,
        },
        {
            id: "current_version_start",
            meta: { label: "Versi Berlaku Mulai" },
            header: () => plainHeader("Versi Berlaku Mulai"),
            cell: ({ row }) => (
                <span className="text-sm tabular-nums text-foreground">
                    {row.original.current_version_start === null ? EMPTY : formatCalendarDate(new Date(`${row.original.current_version_start}T00:00:00Z`))}
                </span>
            ),
        },
        {
            id: "active",
            meta: { label: "Status" },
            header: () => plainHeader("Status"),
            cell: ({ row }) => (
                <StatusPill className={ACTIVE_STYLES[`${row.original.active}`]}>{PATTERN_ACTIVE_LABELS[`${row.original.active}`]}</StatusPill>
            ),
        },
        {
            id: "actions",
            meta: { label: "Aksi" },
            header: () => plainHeader("Aksi"),
            cell: ({ row }) => (
                <Can perm={PERMISSIONS.schedule.manage}>
                    {canDuplicate(row.original.pattern_type) && (
                        <Button asChild type="button" variant="ghost" size="sm">
                            <Link to="/schedule/patterns/new" search={{ salin: row.original.id }} aria-label={`Duplikat ${row.original.name}`}>
                                Duplikat
                            </Link>
                        </Button>
                    )}
                    <Button
                        type="button"
                        variant="ghost"
                        size="sm"
                        disabled={pendingId === row.original.id}
                        onClick={() => onToggleActive(row.original)}
                    >
                        {row.original.active ? "Nonaktifkan" : "Aktifkan"}
                    </Button>
                </Can>
            ),
        },
    ];
};
