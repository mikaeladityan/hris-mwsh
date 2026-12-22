import { useRef, useState, type FormEvent } from "react";
import { zodResolver } from "@hookform/resolvers/zod";
import { useNavigate } from "@tanstack/react-router";
import { format } from "date-fns";
import { useSetAtom } from "jotai";
import { useForm } from "react-hook-form";
import { RequestSettingsTemplateVersionSchema } from "@hris/shared/settings/template.schema";
import { Button } from "@/components/ui/button";
import { ConfirmDialog } from "@/components/ui/dialog/dialog.confirm";
import { DatePickerForm } from "@/components/ui/form/date-picker";
import { Form } from "@/components/ui/form/main";
import { InputForm } from "@/components/ui/form/input";
import { TextareaForm } from "@/components/ui/form/text.area";
import { Sheet, SheetContent, SheetDescription, SheetFooter, SheetHeader, SheetTitle } from "@/components/ui/sheet";
import type { ResponseSettingsChangeDTO, ResponseSettingsTemplateDetailDTO } from "@/lib/contract-types";
import { errorAtom } from "@/shared/store";
import type { CommandOutcomeResult } from "@/hooks/use-command-outcome";
import { LockedByOtherNotice } from "@/features/settings/components/locked-by-other-notice";
import { CloseUncertainDialog, UncertainOutcomeNotice } from "@/features/settings/components/uncertain-outcome";
import { reportSettingsWriteError } from "@/features/settings/components/write-error";
import { SESSION_CHANGED_MESSAGE, writeAnswer } from "@/features/settings/settings-command";
import { useFormTemplateVersion, useTemplateVersionSlot, type TemplateVersionSlot } from "../use.template";

const PanelSchema = RequestSettingsTemplateVersionSchema.omit({ idempotency_key: true });
type PanelValues = { title: string; body: string; effective_from: string; reason: string };

interface Props {
    template: ResponseSettingsTemplateDetailDTO;
    open: boolean;
    onOpenChange: (open: boolean) => void;
}

/** Side panel "Versi Baru" (`ui.md` → template version panel): 4 fields in one group. The body mounts per open, so each open gets an empty form and a new key. */
export function TemplateVersionPanel({ template, open, onOpenChange }: Props) {
    // The body owns the dirty state (DS-O05): the X button and the overlay ask it before they close.
    const requestClose = useRef<() => void>(() => onOpenChange(false));
    // The attempt lives here: this component stays mounted while the sheet closes (FS12).
    const slot = useTemplateVersionSlot();
    return (
        <Sheet open={open} onOpenChange={(next) => (next ? onOpenChange(true) : requestClose.current())}>
            <SheetContent className="w-full gap-0 p-0 sm:max-w-lg">
                {open && <PanelBody template={template} slot={slot} onClose={() => onOpenChange(false)} requestClose={requestClose} />}
            </SheetContent>
        </Sheet>
    );
}

function PanelBody({
    template,
    slot,
    onClose,
    requestClose,
}: {
    template: ResponseSettingsTemplateDetailDTO;
    slot: TemplateVersionSlot;
    onClose: () => void;
    requestClose: React.MutableRefObject<() => void>;
}) {
    const navigate = useNavigate();
    const setToast = useSetAtom(errorAtom);
    const write = useFormTemplateVersion(slot);
    const [confirmClose, setConfirmClose] = useState(false);
    const [confirmDiscard, setConfirmDiscard] = useState(false);

    // An attempt in the slot (a reopened panel) shows its values again.
    const restored = write.attempt?.payload.body;
    const form = useForm<PanelValues>({
        resolver: zodResolver(PanelSchema),
        defaultValues: restored ?? { title: "", body: "", effective_from: template.earliest_effective_from, reason: "" },
    });
    const { errors, isDirty } = form.formState;
    const pending = write.isSaving || form.formState.isSubmitting;
    const blocked = pending || write.lockedByOther;

    const reportError = (error: unknown) => {
        const answer = writeAnswer(error);
        if (answer === "uncertain") return;
        if (answer === "identity") return setToast({ message: SESSION_CHANGED_MESSAGE, details: [] });
        write.settle();
        reportSettingsWriteError(error, { setFieldError: form.setError, setToast, fallback: "Versi gagal diajukan. Coba lagi." });
    };

    const run = async (send: () => Promise<CommandOutcomeResult<ResponseSettingsChangeDTO>>) => {
        try {
            const outcome = await send();
            if (!outcome.sent) return;
            onClose();
            void navigate({ to: "/system-settings/approvals/$changeId", params: { changeId: outcome.response.id } });
        } catch (error) {
            reportError(error);
        }
    };

    const submit = (values: PanelValues) => run(() => write.submit({ key: template.key, body: values }));
    const submitForm = form.handleSubmit(submit);
    // An uncertain form resends the stored attempt: the fields are read-only and the stored values stay as they are.
    const onSubmit = (event: FormEvent) => {
        if (!write.uncertain) return submitForm(event);
        event.preventDefault();
        return run(write.resend);
    };

    // One close flow for Escape, a click outside, the X, and "Batal" (DS-M07): never drop the attempt silently.
    const cancel = () => {
        if (write.isSaving) return;
        if (write.uncertain) return setConfirmClose(true);
        if (isDirty) return setConfirmDiscard(true);
        onClose();
    };
    requestClose.current = cancel;

    return (
        <>
            <SheetHeader className="border-b border-border p-4 pr-12">
                <SheetTitle className="text-base font-bold text-foreground">Versi Baru</SheetTitle>
                <SheetDescription className="font-mono text-xs">{template.key}</SheetDescription>
            </SheetHeader>
            <Form methods={form} noValidate onSubmit={onSubmit} className="flex min-h-0 flex-1 flex-col">
                <div className="flex flex-1 flex-col gap-4 overflow-y-auto p-4">
                    {write.uncertain && <UncertainOutcomeNotice onCheck={() => void write.periksaData()} />}
                    {write.lockedByOther && <LockedByOtherNotice />}
                    <fieldset disabled={write.uncertain || write.lockedByOther} className="flex flex-col gap-4">
                        <InputForm name="title" control={form.control} label="Judul" required maxLength={200} autoComplete="off" error={errors.title} />
                        <div className="flex flex-col gap-1.5">
                            <TextareaForm name="body" control={form.control} label="Isi" required maxLength={2000} rows={6} error={errors.body} />
                            <div className="flex flex-col gap-1 text-xs text-muted-foreground">
                                <span>Placeholder yang boleh dipakai:</span>
                                <ul className="flex flex-wrap gap-1.5">
                                    {template.allowed_placeholders.map((placeholder) => (
                                        <li key={placeholder}>
                                            <code className="rounded border border-border bg-muted px-1.5 py-0.5 text-foreground">{placeholder}</code>
                                        </li>
                                    ))}
                                </ul>
                            </div>
                        </div>
                        <DatePickerForm
                            name="effective_from"
                            control={form.control}
                            label="Berlaku Mulai"
                            required
                            error={errors.effective_from}
                            isDateDisabled={(date) => format(date, "yyyy-MM-dd") < template.earliest_effective_from}
                        />
                        <TextareaForm name="reason" control={form.control} label="Alasan" required maxLength={500} rows={3} error={errors.reason} />
                    </fieldset>
                </div>
                <SheetFooter className="flex-row justify-end gap-2 border-t border-border p-4">
                    <Button type="button" variant="outline" onClick={cancel} disabled={pending}>
                        Batal
                    </Button>
                    <Button type="submit" className="font-bold" disabled={blocked}>
                        {pending ? "Menyimpan..." : write.uncertain ? "Kirim Ulang" : "Ajukan"}
                    </Button>
                </SheetFooter>
            </Form>
            <ConfirmDialog
                open={confirmDiscard}
                onOpenChange={setConfirmDiscard}
                title="Buang perubahan?"
                description="Perubahan yang belum disimpan akan hilang."
                confirmLabel="Buang"
                onConfirm={onClose}
            />
            <CloseUncertainDialog open={confirmClose} onOpenChange={setConfirmClose} onClose={onClose} />
        </>
    );
}
