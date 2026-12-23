import { Link } from "@tanstack/react-router";
import type { ColumnDef } from "@tanstack/react-table";
import { SortableHeader } from "@/components/ui/table/sortable";
import type { ResponseAnnouncementListItemDTO } from "@/lib/contract-types";
import { formatWib } from "@/lib/utils";
import { summarizeAudience } from "../announcement.labels";
import { AnnouncementStatusBadge } from "./announcement-status-badge";

interface Props {
  sortBy?: string;
  sortOrder?: "asc" | "desc";
  onSort: (key: string) => void;
}

const plainHeader = (label: string) => <span className="text-[9px] font-black uppercase">{label}</span>;
const EMPTY = "—";

/** Columns of `/announcement` (announcement/ui.md): the title first and bold (DS-G02), the publish time last. */
export const AnnouncementListColumns = ({ sortBy, sortOrder, onSort }: Props): ColumnDef<ResponseAnnouncementListItemDTO>[] => {
  const sortable = (label: string, sortKey: string) => () => (
    <SortableHeader label={label} sortKey={sortKey} activeSortBy={sortBy} activeSortOrder={sortOrder} onSort={onSort} />
  );
  return [
    {
      id: "title",
      meta: { label: "Judul" },
      header: sortable("Judul", "title"),
      cell: ({ row }) => (
        <Link to="/announcement/$id" params={{ id: row.original.id }} className="text-sm font-bold text-foreground hover:underline">
          {row.original.title}
        </Link>
      ),
    },
    {
      id: "version",
      meta: { label: "Versi" },
      header: () => plainHeader("Versi"),
      cell: ({ row }) => <span className="text-sm tabular-nums text-foreground">{`v${row.original.version_number}`}</span>,
    },
    {
      id: "status",
      meta: { label: "Status" },
      header: () => plainHeader("Status"),
      cell: ({ row }) => <AnnouncementStatusBadge status={row.original.status} />,
    },
    {
      id: "audience",
      meta: { label: "Audiens" },
      header: () => plainHeader("Audiens"),
      cell: ({ row }) => {
        const { scope, detail } = summarizeAudience(row.original.audience);
        return (
          <div className="flex flex-col">
            {scope ? <span className="text-sm text-foreground">{scope}</span> : null}
            <span className="text-xs text-muted-foreground">{detail}</span>
          </div>
        );
      },
    },
    {
      id: "acknowledgement",
      meta: { label: "Konfirmasi" },
      header: () => plainHeader("Konfirmasi"),
      // `ack_count` is null for a version that does not require acknowledgement (A5).
      cell: ({ row }) => (
        <span className="text-sm tabular-nums text-foreground">
          {row.original.ack_count === null ? EMPTY : `${row.original.ack_count} / ${row.original.recipient_count}`}
        </span>
      ),
    },
    {
      id: "published_at",
      meta: { label: "Diterbitkan" },
      header: sortable("Diterbitkan", "published_at"),
      cell: ({ row }) => (
        <span className="text-sm text-foreground">{row.original.published_at ? formatWib(row.original.published_at) : EMPTY}</span>
      ),
    },
  ];
};
