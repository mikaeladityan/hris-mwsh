import { useState } from "react";
import { zodResolver } from "@hookform/resolvers/zod";
import { useForm, useWatch } from "react-hook-form";
import { Button } from "@/components/ui/button";
import { ConfirmDialog } from "@/components/ui/dialog/dialog.confirm";
import { Dialog, DialogContent, DialogDescription, DialogFooter, DialogHeader, DialogTitle } from "@/components/ui/dialog";
import { DatePickerForm } from "@/components/ui/form/date-picker";
import { InputForm } from "@/components/ui/form/input";
import { Form } from "@/components/ui/form/main";
import { Label } from "@/components/ui/label";
import { RadioGroup, RadioGroupItem } from "@/components/ui/radio-group";
import { SubmitFlowNotices } from "@/components/ui/submit-flow-notices";
import { useSubmitFlow } from "@/hooks/use-submit-flow";
import { PublishFormSchema, toSchedulePublishAt, type PublishFormValues } from "../announcement.schema";
import { useAudienceCount } from "../use.announcement";
import {
  useFormAnnouncementPublish,
  useFormAnnouncementSchedule,
  type PublishSlot,
  type ScheduleSlot,
} from "../use.announcement-form";

export const PUBLISH_WARNING = "Isi tidak dapat diubah setelah terbit. Koreksi dibuat sebagai versi baru.";
export const REACKNOWLEDGE_WARNING = "Penerima harus konfirmasi ulang.";

interface Props {
  open: boolean;
  onOpenChange: (open: boolean) => void;
  announcementId: string;
  /** The DRAFT version that publishes. */
  version: { number: number; ack_required: boolean };
  /** True when an earlier version was published: the audience is fixed and the version is a correction (AC5, AC34). */
  correction: boolean;
  /** The slots live in the page that stays mounted while the dialog hides (FS12). */
  publishSlot: PublishSlot;
  scheduleSlot: ScheduleSlot;
}

/** Dialog "Terbitkan Pengumuman?": publish now or schedule, after HR sees the number of recipients (announcement/ui.md). */
export function PublishDialog({ open, ...props }: Props) {
  return open ? <PublishBody {...props} /> : null;
}

/** Mounts with the open dialog, so every open starts with a fresh form. The slots keep an uncertain attempt (FS12). */
function PublishBody({ onOpenChange, announcementId, version, correction, publishSlot, scheduleSlot }: Omit<Props, "open">) {
  const publishWrite = useFormAnnouncementPublish(publishSlot, announcementId, version.number);
  const scheduleWrite = useFormAnnouncementSchedule(scheduleSlot, announcementId, version.number);
  const [confirmClose, setConfirmClose] = useState(false);
  const count = useAudienceCount({ announcement_id: announcementId });
  const form = useForm<PublishFormValues>({
    resolver: zodResolver(PublishFormSchema),
    defaultValues: { mode: scheduleWrite.uncertain ? "schedule" : "now", publish_date: "", publish_time: "" },
  });
  const mode = useWatch({ control: form.control, name: "mode" });
  const close = () => onOpenChange(false);

  const publishFlow = useSubmitFlow({
    form,
    write: publishWrite,
    toCommand: () => ({}),
    onSent: close,
    failedMessage: "Pengumuman gagal diterbitkan. Coba lagi.",
    unprocessableField: "mode",
  });
  const scheduleFlow = useSubmitFlow({
    form,
    write: scheduleWrite,
    toCommand: (values) => ({ publish_at: toSchedulePublishAt(values) }),
    onSent: close,
    failedMessage: "Pengumuman gagal dijadwalkan. Coba lagi.",
    unprocessableField: "mode",
  });
  const flow = mode === "schedule" ? scheduleFlow : publishFlow;
  const uncertain = publishFlow.uncertain || scheduleFlow.uncertain;
  const saving = publishFlow.isSaving || scheduleFlow.isSaving;
  const readOnly = publishFlow.readOnly || scheduleFlow.readOnly;

  // One close flow for Escape, a click outside, "Batal", and the X (DS-M07): never drop the attempt silently.
  const requestClose = () => {
    if (saving) return;
    if (uncertain) setConfirmClose(true);
    else close();
  };

  const submitLabel = flow.isSaving ? "Menyimpan..." : flow.uncertain ? "Kirim Ulang" : mode === "schedule" ? "Jadwalkan" : "Terbitkan";
  const errors = form.formState.errors;

  return (
    <>
      <Dialog open onOpenChange={(next) => !next && requestClose()}>
        <DialogContent className="sm:max-w-md">
          <DialogHeader>
            <DialogTitle>Terbitkan Pengumuman?</DialogTitle>
            <DialogDescription>
              {PUBLISH_WARNING}
              {correction && version.ack_required ? ` ${REACKNOWLEDGE_WARNING}` : ""}
            </DialogDescription>
          </DialogHeader>
          <Form methods={form} noValidate onSubmit={flow.onSubmit} className="flex flex-col gap-4">
            <SubmitFlowNotices flow={flow} />
            <p className="text-sm">
              {count.isError ? (
                <span role="alert" className="text-destructive">{count.error.message}</span>
              ) : count.data ? (
                <>
                  <span className="text-muted-foreground">Jumlah penerima: </span>
                  <span className="font-semibold tabular-nums">{count.data.matching_count.toLocaleString("id-ID")}</span>
                </>
              ) : (
                <span className="text-muted-foreground">Menghitung penerima…</span>
              )}
            </p>
            <fieldset disabled={readOnly} className="flex flex-col gap-4">
              <RadioGroup
                aria-label="Cara terbit"
                value={mode}
                onValueChange={(next) => form.setValue("mode", next as PublishFormValues["mode"])}
                className="gap-2"
              >
                <div className="flex items-center gap-2">
                  <RadioGroupItem id="publish-mode-now" value="now" />
                  <Label htmlFor="publish-mode-now">Terbitkan sekarang</Label>
                </div>
                <div className="flex items-center gap-2">
                  <RadioGroupItem id="publish-mode-schedule" value="schedule" />
                  <Label htmlFor="publish-mode-schedule">Jadwalkan</Label>
                </div>
              </RadioGroup>
              {errors.mode?.message ? <p role="alert" className="text-xs text-destructive">{errors.mode.message}</p> : null}
              {mode === "schedule" ? (
                <div className="grid grid-cols-2 gap-3">
                  <DatePickerForm name="publish_date" control={form.control} label="Tanggal terbit" error={errors.publish_date} />
                  <InputForm name="publish_time" control={form.control} label="Jam terbit (WIB)" placeholder="HH:MM" inputMode="numeric" maxLength={5} autoComplete="off" error={errors.publish_time} />
                </div>
              ) : null}
            </fieldset>
            <DialogFooter>
              <Button type="button" variant="outline" size="sm" onClick={requestClose} disabled={saving}>
                Batal
              </Button>
              <Button type="submit" size="sm" className="font-bold" disabled={saving || publishFlow.lockedByOther || scheduleFlow.lockedByOther}>
                {submitLabel}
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
        onConfirm={close}
      />
    </>
  );
}
