import { Dialog, DialogContent, DialogDescription, DialogHeader, DialogTitle } from "@/components/ui/dialog";
import { Skeleton } from "@/components/ui/skeleton";
import { ApiClientError } from "@/lib/api-error";
import { PUNCH_KIND_LABELS } from "@/features/attendance/attendance.labels";
import { isSafeImageUrl, mapLink } from "@/features/attendance/history.logic";
import { useAttendanceRecordEvidence } from "@/features/attendance/use.attendance";
import { formatClock } from "@/features/attendance/today.logic";

type Props = { recordId: string; timeZone: string; open: boolean; onClose: () => void };

/**
 * `Bukti Absen` (attendance ui.md → Evidence): the selfie and the point as text. It opens only after `Lihat Bukti`, and the
 * read writes an activity line (BR27). The URL goes into an `img` only after a protocol check (FS03, BR47).
 */
export function EvidenceDialog({ recordId, timeZone, open, onClose }: Props) {
  const evidence = useAttendanceRecordEvidence(recordId, open);
  const items = evidence.data?.items ?? [];
  const status = evidence.error instanceof ApiClientError ? evidence.error.status : undefined;

  return (
    <Dialog open={open} onOpenChange={(next) => !next && onClose()}>
      <DialogContent className="sm:max-w-lg">
        <DialogHeader>
          <DialogTitle>Bukti Absen</DialogTitle>
          <DialogDescription>Pembukaan bukti ini dicatat di log aktivitas.</DialogDescription>
        </DialogHeader>
        {evidence.isLoading && <Skeleton className="h-40 w-full" />}
        {evidence.isError && (
          <p role="alert" className="text-sm text-destructive">
            {status === 403 ? "Kamu tidak punya akses ke bukti absen." : status === 404 ? "Bukti tidak ditemukan." : "Bukti gagal dimuat. Coba lagi."}
          </p>
        )}
        {evidence.data && items.length === 0 && <p className="text-sm text-muted-foreground">Bukti sudah dihapus sesuai masa simpan.</p>}
        <ul className="flex flex-col gap-4">
          {items.map((item) => (
            <li key={item.punch_id} className="flex flex-col gap-1.5">
              <p className="text-sm font-semibold">
                {PUNCH_KIND_LABELS[item.kind]} · {formatClock(item.position_at, timeZone)}
              </p>
              {isSafeImageUrl(item.selfie_url, window.location.protocol) ? (
                <img src={item.selfie_url} alt={`Foto ${PUNCH_KIND_LABELS[item.kind]}`} className="w-full rounded-md border border-border" referrerPolicy="no-referrer" />
              ) : (
                <p className="text-sm text-muted-foreground">Foto tidak dapat ditampilkan.</p>
              )}
              <p className="text-xs tabular-nums text-muted-foreground">
                {item.latitude}, {item.longitude}{" "}
                <a href={mapLink(item.latitude, item.longitude)} target="_blank" rel="noopener noreferrer" className="text-primary underline">
                  Buka di Peta
                </a>
              </p>
            </li>
          ))}
        </ul>
      </DialogContent>
    </Dialog>
  );
}
