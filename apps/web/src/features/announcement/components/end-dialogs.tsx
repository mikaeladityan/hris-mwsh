import { useState } from "react";
import { useForm } from "react-hook-form";
import { Button } from "@/components/ui/button";
import { ConfirmDialog } from "@/components/ui/dialog/dialog.confirm";
import { Dialog, DialogContent, DialogDescription, DialogFooter, DialogHeader, DialogTitle } from "@/components/ui/dialog";
import { Form } from "@/components/ui/form/main";
import { SubmitFlowNotices } from "@/components/ui/submit-flow-notices";
import { useSubmitFlow, type SubmitWrite } from "@/hooks/use-submit-flow";
import {
  useFormAnnouncementArchive,
  useFormAnnouncementExpire,
  type ArchiveSlot,
  type ExpireSlot,
} from "../use.announcement-form";

interface BaseProps {
  open: boolean;
  onOpenChange: (open: boolean) => void;
  announcementId: string;
  number: number;
}

interface FrameProps {
  title: string;
  description: string;
  confirmLabel: string;
  failedMessage: string;
  // The two writes differ only in their command type, and both send no field.
  write: SubmitWrite<Record<string, never>, unknown>;
  onClose: () => void;
}

/** The dialogs of the two last actions are one frame: a confirmation with no field and the outcome layer (FS12, DS-M07). */
function ConfirmFrame({ title, description, confirmLabel, failedMessage, write, onClose }: FrameProps) {
  const [confirmClose, setConfirmClose] = useState(false);
  const form = useForm<Record<string, never>>();
  const flow = useSubmitFlow({ form, write, toCommand: () => ({}), onSent: onClose, failedMessage });

  const requestClose = () => {
    if (flow.isSaving) return;
    if (flow.uncertain) setConfirmClose(true);
    else onClose();
  };

  return (
    <>
      <Dialog open onOpenChange={(next) => !next && requestClose()}>
        <DialogContent className="sm:max-w-md">
          <DialogHeader>
            <DialogTitle>{title}</DialogTitle>
            <DialogDescription>{description}</DialogDescription>
          </DialogHeader>
          <Form methods={form} noValidate onSubmit={flow.onSubmit} className="flex flex-col gap-4">
            <SubmitFlowNotices flow={flow} />
            <DialogFooter>
              <Button type="button" variant="outline" size="sm" onClick={requestClose} disabled={flow.isSaving}>
                Batal
              </Button>
              <Button type="submit" size="sm" className="font-bold" disabled={flow.isSaving || flow.lockedByOther}>
                {flow.isSaving ? "Memproses..." : flow.uncertain ? "Kirim Ulang" : confirmLabel}
              </Button>
            </DialogFooter>
          </Form>
        </DialogContent>
      </Dialog>
      <ConfirmDialog
        open={confirmClose}
        onOpenChange={setConfirmClose}
        title="Tutup tanpa memastikan status?"
        description="Perubahan mungkin sudah tersimpan. Pilih Batal, lalu Kirim Ulang atau Periksa Data."
        confirmLabel="Tutup"
        onConfirm={onClose}
      />
    </>
  );
}

export const EXPIRE_DESCRIPTION = "Penerima tidak dapat lagi memberi konfirmasi setelah pengumuman berakhir.";
export const ARCHIVE_DESCRIPTION = "Karyawan tidak lagi melihat pengumuman ini. HR tetap dapat membaca riwayatnya.";

/** Dialog "Akhiri Pengumuman Sekarang?" (announcement/ui.md; AC20). Mounts with the open dialog. */
export function ExpireDialog({ open, slot, ...props }: BaseProps & { slot: ExpireSlot }) {
  return open ? <ExpireBody slot={slot} {...props} /> : null;
}

function ExpireBody({ slot, onOpenChange, announcementId, number }: Omit<BaseProps, "open"> & { slot: ExpireSlot }) {
  const write = useFormAnnouncementExpire(slot, announcementId, number);
  return (
    <ConfirmFrame
      title="Akhiri Pengumuman Sekarang?"
      description={EXPIRE_DESCRIPTION}
      confirmLabel="Akhiri Sekarang"
      failedMessage="Pengumuman gagal diakhiri. Coba lagi."
      write={write}
      onClose={() => onOpenChange(false)}
    />
  );
}

/** Dialog "Arsipkan Pengumuman?" (announcement/ui.md; AC22). Mounts with the open dialog. */
export function ArchiveDialog({ open, slot, ...props }: BaseProps & { slot: ArchiveSlot }) {
  return open ? <ArchiveBody slot={slot} {...props} /> : null;
}

function ArchiveBody({ slot, onOpenChange, announcementId, number }: Omit<BaseProps, "open"> & { slot: ArchiveSlot }) {
  const write = useFormAnnouncementArchive(slot, announcementId, number);
  return (
    <ConfirmFrame
      title="Arsipkan Pengumuman?"
      description={ARCHIVE_DESCRIPTION}
      confirmLabel="Arsipkan"
      failedMessage="Pengumuman gagal diarsipkan. Coba lagi."
      write={write}
      onClose={() => onOpenChange(false)}
    />
  );
}
