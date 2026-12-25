import { useState } from "react";
import { Link } from "@tanstack/react-router";
import { useSetAtom } from "jotai";
import { Button } from "@/components/ui/button";
import { ConfirmDialog } from "@/components/ui/dialog/dialog.confirm";
import { SESSION_CHANGED_MESSAGE } from "@/hooks/use-submit-flow";
import type { CommandOutcomeResult } from "@/hooks/use-command-outcome";
import { ApiOutcomeUnknownError } from "@/lib/api-error";
import type { ResponsePermohonanRequestDTO } from "@/lib/contract-types";
import { classifyMutationOutcome } from "@/lib/mutation-outcome";
import { errorAtom } from "@/shared/store";
import { formatLongRange } from "../permohonan.format";
import { useActionPermohonanCancel, usePermohonanCancelSlot } from "../use.permohonan";
import { CancellationSheet } from "./cancellation-sheet";

const FAILED_MESSAGE = "Permohonan belum dibatalkan. Coba lagi.";
const KIND_NOUN = { TIME_OFF: "cuti", DAY_CHANGE: "ubah hari kerja", ATTENDANCE: "perbaikan absensi", CANCELLATION: "pembatalan" } as const;

/** The dates of the request, as a sentence part. */
function requestDates(request: ResponsePermohonanRequestDTO): string {
    if (request.time_off) return formatLongRange(request.time_off.start_date, request.time_off.end_date);
    if (request.day_change) return formatLongRange(request.day_change.work_date, null);
    if (request.attendance) return formatLongRange(request.attendance.work_date, null);
    return "";
}

/**
 * The actions of the own detail (ui.md → Own detail). Each action follows a flag that the server computed for the caller
 * (`can_cancel`, `cancellable_days`, `can_resubmit`, S10): the client never decides it. A lost answer shows `Kirim Ulang`, which
 * sends the stored attempt with the same key (FS12, DS-M07).
 */
export function PermohonanDetailActions({ request }: { request: ResponsePermohonanRequestDTO }) {
    const slot = usePermohonanCancelSlot();
    const cancel = useActionPermohonanCancel(slot, request.id);
    const setErr = useSetAtom(errorAtom);
    const [asking, setAsking] = useState(false);
    const [sheetOpen, setSheetOpen] = useState(false);

    const run = async (send: () => Promise<CommandOutcomeResult<ResponsePermohonanRequestDTO>>) => {
        try {
            await send();
        } catch (error) {
            if (error instanceof ApiOutcomeUnknownError && error.reason === "identity") return setErr({ message: SESSION_CHANGED_MESSAGE });
            // An uncertain outcome keeps the attempt: the bar now shows `Kirim Ulang`.
            if (classifyMutationOutcome(error) === "uncertain") return;
            cancel.settle();
            setErr({ message: error instanceof Error && error.message ? error.message : FAILED_MESSAGE });
        }
    };

    // BR17: only an approved leave or day change has days to cancel; an attendance fix never does.
    const canRequestCancellation =
        request.status === "APPROVED" && (request.kind === "TIME_OFF" || request.kind === "DAY_CHANGE") && request.cancellable_days.length > 0;

    if (cancel.uncertain) {
        return (
            <Button type="button" variant="outline" disabled={cancel.isSaving} onClick={() => void run(cancel.resend)}>
                {cancel.isSaving ? "Mengirim..." : "Kirim Ulang"}
            </Button>
        );
    }
    if (!request.can_cancel && !canRequestCancellation && !request.can_resubmit) return null;

    return (
        <>
            {request.can_cancel && (
                <>
                    <Button type="button" variant="destructive" disabled={cancel.isSaving || cancel.lockedByOther} onClick={() => setAsking(true)}>
                        Batalkan Permohonan
                    </Button>
                    <ConfirmDialog
                        open={asking}
                        onOpenChange={setAsking}
                        title={`Batalkan permohonan ${KIND_NOUN[request.kind]} ${requestDates(request)}?`}
                        description="Permohonan yang dibatalkan tidak dapat dikembalikan. Anda dapat mengajukan permohonan baru."
                        confirmLabel="Batalkan Permohonan"
                        cancelLabel="Kembali"
                        variant="destructive"
                        onConfirm={async () => {
                            setAsking(false);
                            await run(() => cancel.submit({ id: request.id }));
                        }}
                    />
                </>
            )}
            {canRequestCancellation && (
                <>
                    <Button type="button" variant="outline" onClick={() => setSheetOpen(true)}>
                        Ajukan Pembatalan
                    </Button>
                    <CancellationSheet requestId={request.id} days={request.cancellable_days} open={sheetOpen} onOpenChange={setSheetOpen} />
                </>
            )}
            {request.can_resubmit && (
                <Button asChild variant="outline">
                    <Link to="/me/permohonan/baru" search={{ ulang: request.id }}>
                        Ajukan Ulang
                    </Link>
                </Button>
            )}
        </>
    );
}
