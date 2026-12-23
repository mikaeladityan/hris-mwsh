import { useSetAtom } from "jotai";
import { ConfirmDialog } from "@/components/ui/dialog/dialog.confirm";
import { MutationOutcomeNotice } from "@/components/ui/mutation-outcome-notice";
import { ApiClientError } from "@/lib/api-error";
import type { AttendanceGeofenceVersionDTO } from "@/lib/contract-types";
import { classifyMutationOutcome } from "@/lib/mutation-outcome";
import { errorAtom } from "@/shared/store";
import { useFormGeofenceVersionCancel, type VersionCancelSlot } from "@/features/attendance/use.attendance-commands";

type Props = {
  locationId: string;
  version: AttendanceGeofenceVersionDTO;
  /** The attempt slot of the page: it stays mounted, so a lost answer survives a close of the dialog (FS12). */
  slot: VersionCancelSlot;
  onClose: () => void;
};

/**
 * `Batalkan Versi` (attendance ui.md → Titik Absen, AC12): one confirm. The cancel is a command on the shared outcome layer
 * (FS10, FS12): one key for each attempt, and a lost answer shows "Kirim Ulang", which sends the same key and the same row
 * version. A confirmed refusal (`VERSION_IN_USE`) shows in the one error channel and frees the attempt.
 */
export function VersionCancelDialog({ locationId, version, slot, onClose }: Props) {
  const write = useFormGeofenceVersionCancel(slot, { locationId, versionId: version.id });
  const setErr = useSetAtom(errorAtom);

  const confirm = async () => {
    const resend = write.uncertain;
    try {
      if (resend) await write.resend();
      else await write.submit({ row_version: version.row_version });
    } catch (error) {
      // A first send answered for sure is a refusal that stored nothing. A lost answer, or a rejected resend, stays uncertain.
      if (!resend && error instanceof ApiClientError && classifyMutationOutcome(error) === "failure") {
        write.settle();
        setErr({ message: error.message });
      }
      throw error;
    }
  };

  return (
    <ConfirmDialog
      open
      onOpenChange={(open) => !open && onClose()}
      title="Batalkan Versi"
      description="Versi ini belum berlaku dan belum dipakai. Setelah dibatalkan, versi tidak dapat dipakai lagi."
      confirmLabel={write.uncertain ? "Kirim Ulang" : "Batalkan Versi"}
      cancelLabel="Kembali"
      variant="destructive"
      isPending={write.isSaving}
      onConfirm={confirm}
    >
      {write.uncertain && (
        <MutationOutcomeNotice
          title="Status pembatalan belum pasti"
          description="Server belum memberi jawaban yang dapat dibaca. Pilih Kirim Ulang untuk memastikan. Versi tidak akan dibatalkan dua kali."
        />
      )}
    </ConfirmDialog>
  );
}
