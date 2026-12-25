import { useEffect, useState } from "react";
import { Button } from "@/components/ui/button";
import { Dialog, DialogContent, DialogDescription, DialogFooter, DialogHeader, DialogTitle } from "@/components/ui/dialog";
import { Label } from "@/components/ui/label";
import { Textarea } from "@/components/ui/textarea";

const NOTE_MAX = 500;
const copyFor = (subject: string) =>
    ({
        APPROVE: { title: `Setujui ${subject}?`, description: "Catatan boleh dikosongkan. Karyawan melihat catatan ini.", confirm: "Setujui", variant: "success" },
        REJECT: { title: `Tolak ${subject}?`, description: "Tulis alasan penolakan agar karyawan tahu. Catatan boleh dikosongkan.", confirm: "Tolak", variant: "destructive" },
    }) as const;

interface Props {
    /** What the dialog decides, inside the title: "permohonan" (default) or "perintah lembur". */
    subject?: string;
    /** The decision to confirm. Null: the dialog is closed. */
    decision: "APPROVE" | "REJECT" | null;
    onClose: () => void;
    /** Returns a message when the note is not valid; the dialog then stays open. */
    onConfirm: (decision: "APPROVE" | "REJECT", note: string) => Promise<string | null>;
}

/** The dialog of `Setujui` and `Tolak` (permohonan ui.md → Decision): an optional note and one finishing action (DS-B03). */
export function PermohonanDecisionDialog({ decision, onClose, onConfirm, subject = "permohonan" }: Props) {
    const [note, setNote] = useState("");
    const [problem, setProblem] = useState<string | null>(null);
    const [busy, setBusy] = useState(false);
    useEffect(() => {
        if (decision) {
            setNote("");
            setProblem(null);
        }
    }, [decision]);
    if (!decision) return null;
    const copy = copyFor(subject)[decision];

    const send = async () => {
        setBusy(true);
        const message = await onConfirm(decision, note);
        setBusy(false);
        setProblem(message);
    };

    return (
        <Dialog open onOpenChange={(open) => !open && !busy && onClose()}>
            <DialogContent className="sm:max-w-md">
                <DialogHeader>
                    <DialogTitle>{copy.title}</DialogTitle>
                    <DialogDescription>{copy.description}</DialogDescription>
                </DialogHeader>
                <div className="flex flex-col gap-2">
                    <Label htmlFor="decision-note">Catatan (opsional)</Label>
                    <Textarea id="decision-note" rows={3} maxLength={NOTE_MAX + 1} value={note} onChange={(event) => setNote(event.target.value)} aria-invalid={problem !== null} />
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
                    <Button type="button" variant={copy.variant} disabled={busy} onClick={() => void send()}>
                        {busy ? "Mengirim..." : copy.confirm}
                    </Button>
                </DialogFooter>
            </DialogContent>
        </Dialog>
    );
}
