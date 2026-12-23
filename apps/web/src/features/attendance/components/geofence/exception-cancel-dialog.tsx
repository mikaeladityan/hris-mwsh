import { useMemo } from "react";
import type { z } from "zod";
import { zodResolver } from "@hookform/resolvers/zod";
import { useForm } from "react-hook-form";
import { RequestAttendanceGeofenceExceptionCancelSchema } from "@hris/shared/attendance/geofence-exception.schema";
import { Button } from "@/components/ui/button";
import { Dialog, DialogContent, DialogDescription, DialogFooter, DialogHeader, DialogTitle } from "@/components/ui/dialog";
import { Form } from "@/components/ui/form/main";
import { TextareaForm } from "@/components/ui/form/text.area";
import { useActionGeofenceExceptionCancel } from "@/features/attendance/use.attendance-actions";

// The form holds the reason only. The outcome of a repeat is one key for the open dialog (below).
const CancelFormSchema = RequestAttendanceGeofenceExceptionCancelSchema.pick({ reason: true });
type CancelFormValues = z.input<typeof CancelFormSchema>;

type Props = { exceptionId: string | null; onClose: () => void };

/** `Batalkan` of an exception: a Dialog with one required reason (attendance ui.md → Pengecualian). */
export function ExceptionCancelDialog({ exceptionId, onClose }: Props) {
  const cancel = useActionGeofenceExceptionCancel();
  // One key for each exception that the dialog opens for: a repeat of the same confirm is the same command, and another
  // exception is another command (FS10). The dialog stays mounted, so the key follows the id and not the mount.
  const key = useMemo(() => crypto.randomUUID(), [exceptionId]);
  const form = useForm<CancelFormValues>({ resolver: zodResolver(CancelFormSchema), defaultValues: { reason: "" } });

  const submit = form.handleSubmit(async (values) => {
    if (exceptionId === null) return;
    try {
      await cancel.mutateAsync({ id: exceptionId, body: { reason: values.reason, idempotency_key: key } });
      form.reset();
      onClose();
    } catch {
      // The hook shows the error through the error channel; the dialog stays open for a retry.
    }
  });

  return (
    <Dialog open={exceptionId !== null} onOpenChange={(open) => !open && !cancel.isPending && onClose()}>
      <DialogContent className="sm:max-w-md">
        <DialogHeader>
          <DialogTitle>Batalkan Pengecualian</DialogTitle>
          <DialogDescription>Karyawan kembali dicek terhadap Titik Absen. Alasan wajib diisi.</DialogDescription>
        </DialogHeader>
        <Form methods={form} noValidate onSubmit={submit} className="flex flex-col gap-4">
          <TextareaForm name="reason" control={form.control} label="Alasan" maxLength={1000} required error={form.formState.errors.reason} />
          <DialogFooter>
            <Button type="button" variant="outline" onClick={onClose} disabled={cancel.isPending}>
              Kembali
            </Button>
            <Button type="submit" variant="destructive" disabled={cancel.isPending}>
              {cancel.isPending ? "Menyimpan..." : "Batalkan Pengecualian"}
            </Button>
          </DialogFooter>
        </Form>
      </DialogContent>
    </Dialog>
  );
}
