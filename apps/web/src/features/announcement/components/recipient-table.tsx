import { useMemo } from "react";
import type { ColumnDef } from "@tanstack/react-table";
import { TableLoadError } from "@/components/table-load-error";
import { Button } from "@/components/ui/button";
import { StatusPill } from "@/components/ui/status-pill";
import { DataTable } from "@/components/ui/table/data";
import { TableSkeleton } from "@/components/ui/usage/table.skeleton";
import type { ResponseAnnouncementRecipientDTO } from "@/lib/contract-types";
import { formatWib } from "@/lib/utils";
import type { QueryAnnouncementDetailDTO } from "@hris/shared/announcement/announcement-query.schema";
import { RECIPIENT_EMPLOYEE_STATUS_LABELS } from "../announcement.labels";
import { useAnnouncementRecipients } from "../use.announcement";

interface Props {
  announcementId: string;
  number: number;
  state: QueryAnnouncementDetailDTO;
  onAckStatus: (status?: QueryAnnouncementDetailDTO["ack_status"]) => void;
  onPage: (page: number) => void;
}

const plainHeader = (label: string) => <span className="text-[9px] font-black uppercase">{label}</span>;

const COLUMNS: ColumnDef<ResponseAnnouncementRecipientDTO>[] = [
  {
    id: "employee_number",
    meta: { label: "Nomor" },
    header: () => plainHeader("Nomor"),
    cell: ({ row }) => <span className="text-sm font-bold tabular-nums">{row.original.employee_number}</span>,
  },
  {
    id: "full_name",
    meta: { label: "Nama" },
    header: () => plainHeader("Nama"),
    cell: ({ row }) => <span className="text-sm">{row.original.full_name}</span>,
  },
  {
    id: "employee_status",
    meta: { label: "Status" },
    header: () => plainHeader("Status"),
    cell: ({ row }) => <span className="text-sm">{RECIPIENT_EMPLOYEE_STATUS_LABELS[row.original.employee_status]}</span>,
  },
  {
    id: "acknowledged_at",
    meta: { label: "Waktu" },
    header: () => plainHeader("Waktu"),
    cell: ({ row }) => {
      const { acknowledged_at, overdue } = row.original;
      if (acknowledged_at) return <span className="text-sm">{formatWib(acknowledged_at)}</span>;
      return (
        <span className="flex items-center gap-2 text-sm text-muted-foreground">
          Belum konfirmasi
          {overdue ? <StatusPill className="border-destructive/25 bg-destructive/10 text-destructive">Terlambat</StatusPill> : null}
        </span>
      );
    },
  },
];

/**
 * The recipient table of one version (announcement/ui.md, AC36). The filter "Belum konfirmasi" and the page live in
 * the URL (FD04). The API sorts and pages; the table shows what it sends (FU06).
 */
export function RecipientTable({ announcementId, number, state, onAckStatus, onPage }: Props) {
  const recipients = useAnnouncementRecipients(announcementId, number, state);
  const columns = useMemo(() => COLUMNS, []);
  const pending = state.ack_status === "pending";
  const items = recipients.data?.items ?? [];

  return (
    <section aria-labelledby="recipients-title" className="space-y-3">
      <div className="flex flex-wrap items-center justify-between gap-2">
        <h2 id="recipients-title" className="text-sm font-semibold">Penerima</h2>
        <div className="flex gap-1" role="group" aria-label="Filter konfirmasi">
          <Button type="button" size="sm" variant={pending ? "outline" : "default"} aria-pressed={!pending} onClick={() => onAckStatus(undefined)}>
            Semua
          </Button>
          <Button type="button" size="sm" variant={pending ? "default" : "outline"} aria-pressed={pending} onClick={() => onAckStatus("pending")}>
            Belum konfirmasi
          </Button>
        </div>
      </div>
      {recipients.isError ? (
        <TableLoadError object="penerima" onRetry={() => void recipients.refetch()} />
      ) : recipients.isLoading ? (
        <TableSkeleton />
      ) : items.length === 0 ? (
        <p className="py-6 text-center text-sm text-muted-foreground">
          {pending ? "Tidak ada penerima yang belum konfirmasi." : "Belum ada penerima."}
        </p>
      ) : (
        <DataTable
          tableId="announcement-recipients"
          columns={columns}
          data={items}
          getRowId={(row) => row.employee_id}
          page={state.ack_page ?? 1}
          pageSize={state.ack_take ?? 25}
          total={recipients.data?.total ?? 0}
          pageLength={[state.ack_take ?? 25]}
          onPageChange={onPage}
          onPageSizeChange={() => undefined}
        />
      )}
    </section>
  );
}
