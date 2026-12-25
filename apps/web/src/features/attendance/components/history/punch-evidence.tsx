import { useState } from "react";
import { Button } from "@/components/ui/button";
import { Skeleton } from "@/components/ui/skeleton";
import { ApiClientError } from "@/lib/api-error";
import { isSafeImageUrl, mapLink } from "@/features/attendance/history.logic";
import { useMyPunchEvidence } from "@/features/attendance/use.attendance";

type PunchEvidenceProps = { punchId: string; label: string };

/**
 * The own selfie and point of one punch (AC38, BR27). It loads only after the employee taps the button, because the
 * presigned URL lives 60 seconds (BR47). The URL goes into an `img` only after a protocol check (FS03).
 */
export function PunchEvidence({ punchId, label }: PunchEvidenceProps) {
  const [open, setOpen] = useState(false);
  const evidence = useMyPunchEvidence(open ? punchId : undefined);

  if (!open) {
    return (
      <Button type="button" variant="outline" className="h-11 rounded-md" onClick={() => setOpen(true)}>
        {label}
      </Button>
    );
  }
  if (evidence.isLoading) return <Skeleton className="h-24 w-full rounded-md" />;
  if (evidence.isError) {
    const gone = evidence.error instanceof ApiClientError && evidence.error.status === 404;
    return (
      <p role="alert" className="text-sm text-muted-foreground">
        {gone ? "Bukti tidak tersedia." : "Bukti gagal dimuat. Coba lagi."}
      </p>
    );
  }
  const items = evidence.data?.items ?? [];
  if (items.length === 0) {
    return <p className="text-sm text-muted-foreground">Bukti sudah dihapus sesuai masa simpan.</p>;
  }
  return (
    <ul className="flex flex-col gap-2">
      {items.map((item) => (
        <li key={item.punch_id} className="flex flex-col gap-1.5">
          {isSafeImageUrl(item.selfie_url, window.location.protocol) ? (
            <img src={item.selfie_url} alt={label} className="w-full rounded-md" referrerPolicy="no-referrer" />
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
  );
}
