import { zodResolver } from "@hookform/resolvers/zod";
import { useForm } from "react-hook-form";
import type { z } from "zod";
import { RequestAttendanceGeofenceExceptionCancelSchema } from "@hris/shared/attendance/geofence-exception.schema";
import { Button } from "@/components/ui/button";
import { Dialog, DialogContent, DialogDescription, DialogFooter, DialogHeader, DialogTitle } from "@/components/ui/dialog";
import { Form } from "@/components/ui/form/main";
import { TextareaForm } from "@/components/ui/form/text.area";
import { SubmitFlowNotices } from "@/components/ui/submit-flow-notices";
import { useSubmitFlow } from "@/hooks/use-submit-flow";
import {
  useFormGeofenceExceptionCancel,
  type ExceptionCancelCommand,
  type ExceptionCancelSlot,
} from "@/features/attendance/use.attendance-commands";

// The form holds the reason only. The outcome layer adds one key for each attempt and keeps it while the answer is lost.
const CancelFormSchema = RequestAttendanceGeofenceExceptionCancelSchema.pick({ reason: true });
type CancelFormValues = z.input<typeof CancelFormSchema>;

type Props = {
  exceptionId: string | null;
  /** The attempt slot of the list: it stays mounted, so a lost answer survives a close of the dialog (FS12). */
  slot: ExceptionCancelSlot;
  onClose: () => void;
};

/** `Batalkan` of an exception: a Dialog with one required reason (attendance ui.md → Pengecualian). */
export function ExceptionCancelDialog({ exceptionId, slot, onClose }: Props) {
  return (
    <Dialog open={exceptionId !== null} onOpenChange={(open) => !open && onClose()}>
      <DialogContent className="sm:max-w-md">{exceptionId !== null && <DialogBody key={exceptionId} exceptionId={exceptionId} slot={slot} onClose={onClose} />}</DialogContent>
    </Dialog>
  );
}

function DialogBody({ exceptionId, slot, onClose }: { exceptionId: string; slot: ExceptionCancelSlot; onClose: () => void }) {
  const write = useFormGeofenceExceptionCancel(slot, exceptionId);
  const form = useForm<CancelFormValues>({ resolver: zodResolver(CancelFormSchema), defaultValues: { reason: "" } });
  const flow = useSubmitFlow<CancelFormValues, ExceptionCancelCommand, unknown>({
    form,
    write,
    toCommand: (values) => ({ reason: values.reason }),
    onSent: onClose,
    failedMessage: "Pengecualian gagal dibatalkan",
  });

  return (
    <>
      <DialogHeader>
        <DialogTitle>Batalkan Pengecualian</DialogTitle>
        <DialogDescription>Karyawan kembali dicek terhadap Titik Absen. Alasan wajib diisi.</DialogDescription>
      </DialogHeader>
      <Form methods={form} noValidate onSubmit={flow.onSubmit} className="flex flex-col gap-4">
        <SubmitFlowNotices flow={flow} />
        <fieldset disabled={flow.readOnly}>
          <TextareaForm name="reason" control={form.control} label="Alasan" maxLength={1000} required error={form.formState.errors.reason} />
        </fieldset>
        <DialogFooter>
          <Button type="button" variant="outline" onClick={onClose} disabled={flow.isSaving}>
            Kembali
          </Button>
          <Button type="submit" variant="destructive" disabled={flow.isSaving || flow.lockedByOther}>
            {flow.isSaving ? "Menyimpan..." : flow.uncertain ? "Kirim Ulang" : "Batalkan Pengecualian"}
          </Button>
        </DialogFooter>
      </Form>
    </>
  );
}
