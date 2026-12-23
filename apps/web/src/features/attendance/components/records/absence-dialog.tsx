import { zodResolver } from "@hookform/resolvers/zod";
import { useForm } from "react-hook-form";
import type { z } from "zod";
import { RequestAttendanceAbsenceSchema } from "@hris/shared/attendance/absence.schema";
import { Button } from "@/components/ui/button";
import { Dialog, DialogContent, DialogDescription, DialogFooter, DialogHeader, DialogTitle } from "@/components/ui/dialog";
import { Form } from "@/components/ui/form/main";
import { TextareaForm } from "@/components/ui/form/text.area";
import { SubmitFlowNotices } from "@/components/ui/submit-flow-notices";
import { useSubmitFlow } from "@/hooks/use-submit-flow";
import type { ResponseAttendanceRecordDetailDTO } from "@/lib/contract-types";
import { useFormAttendanceAbsence, type AbsenceCommand, type AbsenceSlot } from "@/features/attendance/use.attendance-commands";

// The form holds the reason only. The employee, the date, and the period come from the record that the page shows (BR20, BR22).
const AbsenceFormSchema = RequestAttendanceAbsenceSchema.pick({ reason: true });
type AbsenceFormValues = z.input<typeof AbsenceFormSchema>;

type Props = {
  detail: ResponseAttendanceRecordDetailDTO;
  slot: AbsenceSlot;
  open: boolean;
  onClose: () => void;
};

/** `Tetapkan Tidak Hadir` (attendance ui.md → Absence): a Dialog with one required reason. It is not a penalty (AC24). */
export function AbsenceDialog({ detail, slot, open, onClose }: Props) {
  const write = useFormAttendanceAbsence(slot, {
    employeeId: detail.employee_id,
    workDate: detail.work_date,
    occurrenceNo: detail.occurrence_no,
  });
  const form = useForm<AbsenceFormValues>({ resolver: zodResolver(AbsenceFormSchema), defaultValues: { reason: "" } });
  const flow = useSubmitFlow<AbsenceFormValues, AbsenceCommand, unknown>({
    form,
    write,
    toCommand: (values) => ({
      employee_id: detail.employee_id,
      work_date: detail.work_date,
      occurrence_no: detail.occurrence_no,
      reason: values.reason,
    }),
    onSent: onClose,
    failedMessage: "Tidak hadir gagal ditetapkan",
  });

  return (
    <Dialog open={open} onOpenChange={(next) => !next && !flow.isSaving && onClose()}>
      <DialogContent className="sm:max-w-md">
        <DialogHeader>
          <DialogTitle>Tetapkan Tidak Hadir</DialogTitle>
          <DialogDescription>
            {detail.employee_number} · {detail.employee_name}, periode {detail.occurrence_no}. Alasan wajib diisi dan tercatat di log aktivitas.
          </DialogDescription>
        </DialogHeader>
        <Form methods={form} noValidate onSubmit={flow.onSubmit} className="flex flex-col gap-4">
          <SubmitFlowNotices flow={flow} />
          <fieldset disabled={flow.readOnly}>
            <TextareaForm name="reason" control={form.control} label="Alasan" maxLength={1000} required error={form.formState.errors.reason} />
          </fieldset>
          <DialogFooter>
            <Button type="button" variant="outline" onClick={onClose} disabled={flow.isSaving}>
              Batal
            </Button>
            <Button type="submit" disabled={flow.isSaving || flow.lockedByOther}>
              {flow.isSaving ? "Menyimpan..." : flow.uncertain ? "Kirim Ulang" : "Tetapkan"}
            </Button>
          </DialogFooter>
        </Form>
      </DialogContent>
    </Dialog>
  );
}
