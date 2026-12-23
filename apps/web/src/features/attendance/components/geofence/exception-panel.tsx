import { useState } from "react";
import { zodResolver } from "@hookform/resolvers/zod";
import { useForm } from "react-hook-form";
import { Button } from "@/components/ui/button";
import { DatePickerForm } from "@/components/ui/form/date-picker";
import { Form } from "@/components/ui/form/main";
import { SelectForm } from "@/components/ui/form/select";
import { TextareaForm } from "@/components/ui/form/text.area";
import { Sheet, SheetContent, SheetDescription, SheetHeader, SheetTitle } from "@/components/ui/sheet";
import { SubmitFlowNotices } from "@/components/ui/submit-flow-notices";
import { useSubmitFlow } from "@/hooks/use-submit-flow";
import { ExceptionFormSchema, toExceptionCommand, type ExceptionFormValues } from "@/features/attendance/exception-form.schema";
import { useAttendanceEmployeeLookup } from "@/features/attendance/use.attendance";
import {
  useFormGeofenceException,
  useGeofenceExceptionSlot,
  type GeofenceExceptionCommand,
} from "@/features/attendance/use.attendance-commands";

type Props = { open: boolean; onClose: () => void };

/**
 * The side panel `Tambah Pengecualian` (attendance ui.md → Pengecualian, DS-F04): employee, from, until, reason. Four fields.
 * `valid_until` is exclusive (AC13). An overlap with a live exception is a 409 at the start date.
 */
export function ExceptionPanel({ open, onClose }: Props) {
  const slot = useGeofenceExceptionSlot();
  const write = useFormGeofenceException(slot);
  const [search, setSearch] = useState("");
  const employees = useAttendanceEmployeeLookup({ search: search || undefined, take: 20 });
  const form = useForm<ExceptionFormValues>({
    resolver: zodResolver(ExceptionFormSchema),
    defaultValues: { employee_id: "", valid_from: "", valid_until: "", reason: "" },
  });
  const flow = useSubmitFlow<ExceptionFormValues, GeofenceExceptionCommand, unknown>({
    form,
    write,
    toCommand: (values) => toExceptionCommand(ExceptionFormSchema.parse(values)),
    onSent: () => {
      form.reset();
      onClose();
    },
    failedMessage: "Pengecualian gagal disimpan",
    conflictField: "valid_from",
  });

  return (
    <Sheet open={open} onOpenChange={(next) => !next && !flow.isSaving && onClose()}>
      <SheetContent side="right" className="w-full overflow-auto sm:max-w-md" aria-describedby={undefined}>
        <SheetHeader>
          <SheetTitle>Tambah Pengecualian</SheetTitle>
          <SheetDescription>Karyawan tidak dicek terhadap Titik Absen selama masa pengecualian. Alasan tercatat di log aktivitas.</SheetDescription>
        </SheetHeader>
        <Form methods={form} noValidate onSubmit={flow.onSubmit} className="flex flex-col gap-4 p-4">
          <SubmitFlowNotices flow={flow} />
          <fieldset disabled={flow.readOnly} className="flex flex-col gap-4">
            <SelectForm
              name="employee_id"
              control={form.control}
              label="Karyawan"
              options={(employees.data?.items ?? []).map((item) => ({ value: item.id, label: `${item.employee_number} · ${item.name}` }))}
              isLoading={employees.isLoading}
              canSearching
              onSearchChange={setSearch}
              placeholder="Pilih karyawan"
              required
              error={form.formState.errors.employee_id}
            />
            <DatePickerForm name="valid_from" control={form.control} label="Dari" required error={form.formState.errors.valid_from} />
            <DatePickerForm
              name="valid_until"
              control={form.control}
              label="Sampai (tidak termasuk)"
              required
              error={form.formState.errors.valid_until}
            />
            <TextareaForm name="reason" control={form.control} label="Alasan" maxLength={1000} required error={form.formState.errors.reason} />
          </fieldset>
          <Button type="submit" disabled={flow.isSaving || flow.lockedByOther}>
            {flow.submitLabel}
          </Button>
          <Button type="button" variant="ghost" onClick={onClose} disabled={flow.isSaving}>
            Batal
          </Button>
        </Form>
      </SheetContent>
    </Sheet>
  );
}
