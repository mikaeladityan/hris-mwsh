import { useState } from "react";
import { useForm } from "react-hook-form";
import { zodResolver } from "@hookform/resolvers/zod";
import { PermohonanNoteSchema } from "@hris/shared/permohonan/common.schema";
import { z } from "zod";
import { Button } from "@/components/ui/button";
import { Dialog, DialogContent, DialogDescription, DialogFooter, DialogHeader, DialogTitle } from "@/components/ui/dialog";
import { Form } from "@/components/ui/form/main";
import { TextareaForm } from "@/components/ui/form/text.area";

const copyFor = (subject: string) =>
    ({
        APPROVE: { title: `Setujui ${subject}?`, description: "Catatan boleh dikosongkan. Karyawan melihat catatan ini.", confirm: "Setujui", variant: "success" },
        REJECT: { title: `Tolak ${subject}?`, description: "Tulis alasan penolakan agar karyawan tahu. Catatan boleh dikosongkan.", confirm: "Tolak", variant: "destructive" },
    }) as const;

// The note is optional text. Its bound comes from `@hris/shared` (FF02): an empty text is "no note".
const DecisionFormSchema = z.object({ note: z.string() }).superRefine((values, ctx) => {
    const text = values.note.trim();
    if (text === "") return;
    const note = PermohonanNoteSchema.safeParse(text);
    if (!note.success) ctx.addIssue({ code: "custom", path: ["note"], message: note.error.issues[0]?.message ?? "Catatan tidak valid" });
});
type DecisionFormValues = z.input<typeof DecisionFormSchema>;

interface Props {
    /** What the dialog decides, inside the title: "permohonan" (default) or "perintah lembur". */
    subject?: string;
    /** The decision to confirm. Null: the dialog is closed. */
    decision: "APPROVE" | "REJECT" | null;
    onClose: () => void;
    /** Returns a message when the decision is not accepted; the dialog then stays open. */
    onConfirm: (decision: "APPROVE" | "REJECT", note: string) => Promise<string | null>;
}

/** The dialog of `Setujui` and `Tolak` (permohonan ui.md → Decision): an optional note and one finishing action (DS-B03). */
export function PermohonanDecisionDialog({ decision, onClose, onConfirm, subject = "permohonan" }: Props) {
    if (!decision) return null;
    // Each opening mounts a new form: the note starts empty, with no effect that resets it.
    return <DecisionForm decision={decision} onClose={onClose} onConfirm={onConfirm} subject={subject} />;
}

function DecisionForm({ decision, onClose, onConfirm, subject }: Props & { decision: "APPROVE" | "REJECT"; subject: string }) {
    const form = useForm<DecisionFormValues>({ resolver: zodResolver(DecisionFormSchema), defaultValues: { note: "" } });
    const [problem, setProblem] = useState<string | null>(null);
    const [busy, setBusy] = useState(false);
    const copy = copyFor(subject)[decision];

    const send = form.handleSubmit(async (values) => {
        setBusy(true);
        const message = await onConfirm(decision, values.note);
        setBusy(false);
        setProblem(message);
    });

    return (
        <Dialog open onOpenChange={(open) => !open && !busy && onClose()}>
            <DialogContent className="sm:max-w-md">
                <Form methods={form} onSubmit={(event) => void send(event)} noValidate>
                    <DialogHeader>
                        <DialogTitle>{copy.title}</DialogTitle>
                        <DialogDescription>{copy.description}</DialogDescription>
                    </DialogHeader>
                    <div className="flex flex-col gap-2 py-4">
                        <TextareaForm control={form.control} name="note" label="Catatan (opsional)" rows={3} unlimited error={form.formState.errors.note} />
                        {problem && (
                            <p role="alert" className="text-xs text-destructive">
                                {problem}
                            </p>
                        )}
                    </div>
                    <DialogFooter>
                        <Button type="button" variant="outline" disabled={busy} onClick={onClose}>
                            Batal
                        </Button>
                        <Button type="submit" variant={copy.variant} disabled={busy}>
                            {busy ? "Mengirim..." : copy.confirm}
                        </Button>
                    </DialogFooter>
                </Form>
            </DialogContent>
        </Dialog>
    );
}
