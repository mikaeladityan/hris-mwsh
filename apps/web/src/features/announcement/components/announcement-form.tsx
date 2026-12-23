import { useEffect } from "react";
import { useWatch, type UseFormReturn } from "react-hook-form";
import { Button } from "@/components/ui/button";
import { CheckboxForm } from "@/components/ui/form/checkbox";
import { DatePickerForm } from "@/components/ui/form/date-picker";
import { Form } from "@/components/ui/form/main";
import { InputForm } from "@/components/ui/form/input";
import { ANNOUNCEMENT_TITLE_MAX } from "@hris/shared/announcement/announcement.schema";
import type { ResponseAnnouncementDTO } from "@/lib/contract-types";
import type { AnnouncementFormValues } from "../announcement.schema";
import { AudienceFields } from "./audience-fields";
import { BodyField } from "./body-field";
import type { PickedEmployee } from "./employee-picker";

interface Props {
  form: UseFormReturn<AnnouncementFormValues>;
  onSubmit: (values: AnnouncementFormValues) => void | Promise<void>;
  onCancel: () => void;
  submitLabel: string;
  pending: boolean;
  /** A message that no field owns (an unmapped server issue). */
  formError?: string | null;
  /** The settings default of "Tampil sampai", in days. Shown as a hint. */
  defaultDisplayDays?: number;
  locked?: { announcementId: string; audience: ResponseAnnouncementDTO["audience"] };
  initialEmployees?: readonly PickedEmployee[];
}

/** The create and edit form (announcement/ui.md): the groups Isi, Audiens, and Aturan konfirmasi. Presentation only. */
export function AnnouncementForm({
  form,
  onSubmit,
  onCancel,
  submitLabel,
  pending,
  formError,
  defaultDisplayDays,
  locked,
  initialEmployees,
}: Props) {
  const { control, formState } = form;
  const errors = formState.errors;
  const ackRequired = useWatch({ control, name: "ack_required" });

  // A due date only exists with the flag (BR22): turning the flag off clears it.
  useEffect(() => {
    if (!ackRequired && form.getValues("due_date")) form.setValue("due_date", "", { shouldDirty: true });
  }, [ackRequired, form]);

  return (
    <Form methods={form} onSubmit={form.handleSubmit(onSubmit)} className="flex w-full flex-col gap-6" noValidate>
      <section aria-labelledby="content-title" className="space-y-4">
        <h2 id="content-title" className="text-sm font-semibold">Isi</h2>
        <InputForm name="title" control={control} label="Judul" maxLength={ANNOUNCEMENT_TITLE_MAX} error={errors.title} />
        <BodyField control={control} name="body" error={errors.body} disabled={pending} />
      </section>

      <AudienceFields locked={locked} initialEmployees={initialEmployees} />

      <section aria-labelledby="ack-title" className="space-y-4">
        <h2 id="ack-title" className="text-sm font-semibold">Aturan konfirmasi</h2>
        <CheckboxForm name="ack_required" control={control} label="Wajib konfirmasi baca" error={errors.ack_required} />
        {ackRequired ? (
          <DatePickerForm name="due_date" control={control} label="Tenggat konfirmasi" clearable error={errors.due_date} />
        ) : null}
        <DatePickerForm
          name="display_ends_on"
          control={control}
          label="Tampil sampai"
          clearable
          description={
            defaultDisplayDays
              ? `Kosong berarti mengikuti bawaan Pengaturan: ${defaultDisplayDays} hari setelah terbit.`
              : "Kosong berarti mengikuti bawaan Pengaturan."
          }
          error={errors.display_ends_on}
        />
      </section>

      {formError ? (
        <p role="alert" className="text-sm text-destructive">{formError}</p>
      ) : null}

      <div className="flex justify-end gap-2">
        <Button type="button" variant="outline" onClick={onCancel} disabled={pending}>
          Batal
        </Button>
        <Button type="submit" disabled={pending}>
          {pending ? "Menyimpan..." : submitLabel}
        </Button>
      </div>
    </Form>
  );
}
