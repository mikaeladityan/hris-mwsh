import { useState } from "react";
import { useForm } from "react-hook-form";
import { zodResolver } from "@hookform/resolvers/zod";
import { useSetAtom } from "jotai";
import { Button } from "@/components/ui/button";
import { ConfirmDialog } from "@/components/ui/dialog/dialog.confirm";
import { Dialog, DialogContent, DialogDescription, DialogFooter, DialogHeader, DialogTitle } from "@/components/ui/dialog";
import { Form } from "@/components/ui/form/main";
import { TextareaForm } from "@/components/ui/form/text.area";
import type { CommandOutcomeResult } from "@/hooks/use-command-outcome";
import { useDeadlineNow } from "@/hooks/use-deadline-now";
import { SESSION_CHANGED_MESSAGE } from "@/hooks/use-submit-flow";
import { ApiOutcomeUnknownError } from "@/lib/api-error";
import type { ResponseOvertimeMyOrderDTO } from "@/lib/contract-types";
import { classifyMutationOutcome } from "@/lib/mutation-outcome";
import { errorAtom } from "@/shared/store";
import { formatLongRange } from "@/features/permohonan/permohonan.format";
import { DeclineFormSchema, declineFormDefaults, toDeclineBody, type DeclineFormValues } from "../overtime-decline.values";
import { canRespondToOrder, formatWindowInZone, orderConflictMessage } from "../overtime.format";
import { useFormOvertimeAccept, useFormOvertimeDecline, useOvertimeAcceptSlot, useOvertimeDeclineSlot } from "../use.overtime";

const FAILED_MESSAGE = "Jawaban belum terkirim. Coba lagi.";

interface Props {
    order: ResponseOvertimeMyOrderDTO;
    /** Loads the order again after a 409: the page then shows the new status and no buttons. */
    reload: () => void;
}

/**
 * The sticky-bar actions of the own order (overtime ui.md → Own order detail). `Terima` and `Tolak` show for an `APPROVED`
 * order before its window starts. Both calls carry the `row_version` that the page loaded. A lost answer shows `Kirim Ulang`,
 * which sends the stored attempt with the same key (FS12, DS-M07). The slots live here, so mount this while the page stays.
 */
export function OvertimeMeActions({ order, reload }: Props) {
    const accept = useFormOvertimeAccept(useOvertimeAcceptSlot(), order.id);
    const decline = useFormOvertimeDecline(useOvertimeDeclineSlot(), order.id);
    const setErr = useSetAtom(errorAtom);
    const [asking, setAsking] = useState(false);
    const [declining, setDeclining] = useState(false);
    // The bar goes empty when `window_start` passes, even when nobody clicks or reloads (overtime ui.md → Own order detail).
    // A dialog that is open then still ends with the 409 of the server, which `run` handles.
    const now = useDeadlineNow([order.window_start]);

    const run = async (send: () => Promise<CommandOutcomeResult<ResponseOvertimeMyOrderDTO>>, settle: () => boolean, onSent?: () => void) => {
        try {
            const result = await send();
            if (result.sent) onSent?.();
        } catch (error) {
            if (error instanceof ApiOutcomeUnknownError && error.reason === "identity") return setErr({ message: SESSION_CHANGED_MESSAGE });
            // An uncertain outcome keeps the attempt: the bar now shows `Kirim Ulang`.
            if (classifyMutationOutcome(error) === "uncertain") return;
            settle();
            const conflict = orderConflictMessage(error);
            if (conflict) {
                setErr({ message: conflict });
                // The order is no longer open to an answer: close a dialog that the time limit left open.
                setAsking(false);
                setDeclining(false);
                reload();
                return;
            }
            setErr({ message: error instanceof Error && error.message ? error.message : FAILED_MESSAGE });
        }
    };

    const busy = accept.isSaving || decline.isSaving;
    const locked = accept.lockedByOther || decline.lockedByOther;

    if (accept.uncertain || decline.uncertain) {
        const write = accept.uncertain ? accept : decline;
        return (
            <Button type="button" variant="outline" disabled={write.isSaving} onClick={() => void run(write.resend, write.settle)}>
                {write.isSaving ? "Mengirim..." : "Kirim Ulang"}
            </Button>
        );
    }
    // The time limit hides the buttons only. A dialog that is already open stays, so its answer ends with the 409 of the server
    // and the page shows the new status (overtime ui.md → Own order detail, tofe-r2-r2-s4-F1).
    const canOpen = canRespondToOrder(order, now);
    if (!canOpen && !asking && !declining) return null;

    const window = formatWindowInZone(order.window_start, order.window_end, order.time_zone);
    return (
        <>
            {canOpen && (
                <>
                    <Button type="button" variant="destructive" disabled={busy || locked} onClick={() => setDeclining(true)}>
                        Tolak
                    </Button>
                    <Button type="button" variant="success" disabled={busy || locked} onClick={() => setAsking(true)}>
                        Terima
                    </Button>
                </>
            )}
            <ConfirmDialog
                open={asking}
                onOpenChange={setAsking}
                title={`Terima perintah lembur ${formatLongRange(order.work_date, null)}?`}
                description={`Jadwal lembur: ${window}.`}
                confirmLabel="Terima"
                cancelLabel="Kembali"
                onConfirm={async () => {
                    setAsking(false);
                    await run(() => accept.submit({ id: order.id, body: { expected_version: order.row_version } }), accept.settle);
                }}
            />
            <DeclineDialog
                open={declining}
                onOpenChange={setDeclining}
                busy={decline.isSaving}
                onSubmit={(values) =>
                    run(() => decline.submit({ id: order.id, body: toDeclineBody(values, order.row_version) }), decline.settle, () => setDeclining(false))
                }
            />
        </>
    );
}

interface DeclineProps {
    open: boolean;
    onOpenChange: (open: boolean) => void;
    busy: boolean;
    onSubmit: (values: DeclineFormValues) => Promise<void>;
}

/** The note is optional (BR2). The form lives inside the content, so each open starts with an empty note. */
function DeclineDialog({ open, onOpenChange, busy, onSubmit }: DeclineProps) {
    return (
        <Dialog open={open} onOpenChange={onOpenChange}>
            <DialogContent className="sm:max-w-md">
                <DialogHeader>
                    <DialogTitle>Tolak Perintah Lembur</DialogTitle>
                    <DialogDescription>Perintah yang ditolak tidak dapat dikembalikan. Catatan boleh dikosongkan.</DialogDescription>
                </DialogHeader>
                <DeclineForm busy={busy} onSubmit={onSubmit} onBack={() => onOpenChange(false)} />
            </DialogContent>
        </Dialog>
    );
}

function DeclineForm({ busy, onSubmit, onBack }: { busy: boolean; onSubmit: (values: DeclineFormValues) => Promise<void>; onBack: () => void }) {
    const form = useForm<DeclineFormValues>({ resolver: zodResolver(DeclineFormSchema), defaultValues: declineFormDefaults() });
    return (
        <Form methods={form} onSubmit={form.handleSubmit((values) => onSubmit(values))} noValidate className="flex flex-col gap-4">
            <TextareaForm control={form.control} name="note" label="Catatan" rows={3} maxLength={500} error={form.formState.errors.note} />
            <DialogFooter>
                <Button type="button" variant="outline" onClick={onBack} disabled={busy}>
                    Kembali
                </Button>
                <Button type="submit" variant="destructive" disabled={busy}>
                    {busy ? "Menolak..." : "Tolak Perintah"}
                </Button>
            </DialogFooter>
        </Form>
    );
}
