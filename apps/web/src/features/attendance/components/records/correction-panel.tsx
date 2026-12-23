import { useMemo, useRef, useState, type MutableRefObject } from "react";
import { zodResolver } from "@hookform/resolvers/zod";
import { useForm } from "react-hook-form";
import { Alert, AlertDescription } from "@/components/ui/alert";
import { Button } from "@/components/ui/button";
import { Form } from "@/components/ui/form/main";
import { DatePickerForm } from "@/components/ui/form/date-picker";
import { InputForm } from "@/components/ui/form/input";
import { SelectForm, type Option } from "@/components/ui/form/select";
import { TextareaForm } from "@/components/ui/form/text.area";
import { Sheet, SheetContent, SheetDescription, SheetHeader, SheetTitle } from "@/components/ui/sheet";
import { SubmitFlowNotices } from "@/components/ui/submit-flow-notices";
import { usePanelGuard } from "@/hooks/use-panel-guard";
import { useSubmitFlow } from "@/hooks/use-submit-flow";
import { apiErrorCode } from "@/lib/api-error";
import type { ResponseAttendanceRecordDetailDTO } from "@/lib/contract-types";
import { CORRECTION_TARGET_LABELS } from "@/features/attendance/attendance.labels";
import { PanelGuardDialogs } from "@/features/attendance/components/panel-guard-dialogs";
import { correctionFormSchemaFor, toCorrectionCommand, type CorrectionFormValues } from "@/features/attendance/correction-form.schema";
import { instantToLocal } from "@/features/attendance/local-time";
import { formatClock } from "@/features/attendance/today.logic";
import { useFormAttendanceCorrection, type CorrectionSlot } from "@/features/attendance/use.attendance-commands";

type Props = {
  detail: ResponseAttendanceRecordDetailDTO;
  slot: CorrectionSlot;
  open: boolean;
  onClose: () => void;
  /** Reads the record again: a stale row version needs the new one. */
  onReload: () => void;
};

export const STALE_TEXT = "Data sudah berubah. Muat ulang";

const TARGET_OPTIONS: Option[] = (["IN", "OUT", "BREAK_START", "BREAK_END"] as const).map((value) => ({
  value,
  label: CORRECTION_TARGET_LABELS[value],
}));

/**
 * The side panel `Ubah Waktu` (attendance ui.md → Correction, DS-F04): kind, new time, reason. Few fields, no line items.
 * HR types the local time of the record zone. A stale row version shows an Alert with a reload (BR42, AC54). The attempt
 * slot lives in the page, so a lost answer survives a close (FS12); the form mounts for each open, and the X button, the
 * overlay, Escape, and `Batal` all ask the discard question when a field changed (DS-O05).
 */
export function CorrectionPanel({ detail, slot, open, onClose, onReload }: Props) {
  // The form owns the dirty state: every close path asks it before the sheet closes.
  const requestClose = useRef<() => void>(onClose);
  return (
    <Sheet open={open} onOpenChange={(next) => (next ? undefined : requestClose.current())}>
      <SheetContent side="right" className="w-full overflow-auto sm:max-w-md" aria-describedby={undefined}>
        {/* The key makes the form start again for another record or a new row version, so a typed value of the old record is never sent with the new version (s9-F1). */}
        {open && <PanelBody key={`${detail.id}:${detail.row_version}`} detail={detail} slot={slot} onClose={onClose} onReload={onReload} requestClose={requestClose} />}
      </SheetContent>
    </Sheet>
  );
}

type BodyProps = Omit<Props, "open"> & { requestClose: MutableRefObject<() => void> };

function PanelBody({ detail, slot, onClose, onReload, requestClose }: BodyProps) {
  const command = useFormAttendanceCorrection(slot, detail.id);
  const [stale, setStale] = useState(false);
  // A stale row version is a confirmed refusal (BR42): the panel shows the reload Alert, and the flow shows the message.
  const write = {
    ...command,
    submit: async (...args: Parameters<typeof command.submit>) => {
      try {
        return await command.submit(...args);
      } catch (error) {
        if (apiErrorCode(error) === "STALE_VERSION") setStale(true);
        throw error;
      }
    },
  };
  const timeZone = detail.time_zone;
  const schema = useMemo(() => correctionFormSchemaFor(timeZone), [timeZone]);
  const initial = instantToLocal(detail.effective_in_at, timeZone);
  const form = useForm<CorrectionFormValues>({
    resolver: zodResolver(schema),
    defaultValues: { target: "IN", break_id: undefined, date: initial?.date ?? detail.work_date, time: initial?.time ?? "", reason: "" },
  });
  const target = form.watch("target");
  const isBreak = target === "BREAK_START" || target === "BREAK_END";

  const flow = useSubmitFlow<CorrectionFormValues, ReturnType<typeof toCommand>, unknown>({
    form,
    write,
    toCommand,
    onSent: onClose,
    failedMessage: "Waktu gagal diubah",
    conflictField: undefined,
  });
  function toCommand(values: CorrectionFormValues) {
    const command = toCorrectionCommand(schema.parse(values), { timeZone, rowVersion: detail.row_version });
    if (command === null) throw new Error("Tanggal atau jam tidak valid");
    return command;
  }
  // While the outcome is uncertain or the send runs, every close asks the DS-M07 question (never "Buang").
  const guard = usePanelGuard({ dirty: form.formState.isDirty, hold: flow.uncertain || flow.isSaving, onClose });
  requestClose.current = () => {
    if (flow.isSaving) return;
    guard.requestClose();
  };

  const breakOptions: Option[] = detail.breaks.map((item, index) => ({
    value: item.id,
    label: `Istirahat ${index + 1} · ${formatClock(item.effective_start_at, timeZone)}`,
  }));

  return (
    <>
        <SheetHeader>
          <SheetTitle>Ubah Waktu</SheetTitle>
          <SheetDescription>
            {detail.employee_number} · {detail.employee_name}
          </SheetDescription>
        </SheetHeader>
        <Form methods={form} noValidate onSubmit={flow.onSubmit} className="flex flex-col gap-4 p-4">
          <SubmitFlowNotices flow={flow} />
          {stale && (
            <StaleVersionAlert
              onReload={() => {
                onReload();
                onClose();
              }}
            />
          )}
          <fieldset disabled={flow.readOnly} className="flex flex-col gap-4">
            <SelectForm
              name="target"
              control={form.control}
              label="Jenis"
              options={TARGET_OPTIONS}
              required
              onValueChange={(value) => value !== "BREAK_START" && value !== "BREAK_END" && form.setValue("break_id", undefined)}
              error={form.formState.errors.target}
            />
            {isBreak && (
              <SelectForm
                name="break_id"
                control={form.control}
                label="Istirahat"
                options={breakOptions}
                placeholder="Pilih istirahat"
                required
                error={form.formState.errors.break_id}
              />
            )}
            <DatePickerForm name="date" control={form.control} label="Tanggal" required error={form.formState.errors.date} />
            <InputForm
              name="time"
              control={form.control}
              label="Jam (JJ:MM)"
              placeholder="09:30"
              inputMode="numeric"
              maxLength={5}
              required
              error={form.formState.errors.time}
            />
            <TextareaForm name="reason" control={form.control} label="Alasan" maxLength={1000} required error={form.formState.errors.reason} />
          </fieldset>
          <Button type="submit" disabled={flow.isSaving || flow.lockedByOther}>
            {flow.submitLabel}
          </Button>
          <Button type="button" variant="ghost" onClick={() => requestClose.current()} disabled={flow.isSaving}>
            Batal
          </Button>
        </Form>
        <PanelGuardDialogs guard={guard} />
    </>
  );
}

/** The Alert of the detail page for a stale row version, with the reload (AC54). */
export function StaleVersionAlert({ onReload }: { onReload: () => void }) {
  return (
    <Alert variant="warning" data-testid="stale-alert">
      <AlertDescription className="flex items-center justify-between gap-2">
        <span>{STALE_TEXT}</span>
        <Button type="button" variant="outline" size="sm" onClick={onReload}>
          Muat Ulang
        </Button>
      </AlertDescription>
    </Alert>
  );
}
