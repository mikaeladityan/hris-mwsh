import { useState } from "react";
import { useSetAtom } from "jotai";
import { Button } from "@/components/ui/button";
import { ConfirmDialog } from "@/components/ui/dialog/dialog.confirm";
import { SESSION_CHANGED_MESSAGE } from "@/hooks/use-submit-flow";
import { ApiClientError, ApiOutcomeUnknownError, apiErrorCode } from "@/lib/api-error";
import type { ResponseOvertimeOrderDTO } from "@/lib/contract-types";
import { classifyMutationOutcome } from "@/lib/mutation-outcome";
import { errorAtom } from "@/shared/store";
import { formatLongRange } from "@/features/permohonan/permohonan.format";
import { ORDER_CHANGED_MESSAGE } from "../overtime.format";
import { useActionOvertimeCancel, useOvertimeCancelSlot } from "../use.overtime";

const FAILED_MESSAGE = "Perintah belum dibatalkan. Coba lagi.";
const STARTED_MESSAGE = "Perintah sudah dimulai dan tidak dapat dibatalkan.";

interface Props {
    order: ResponseOvertimeOrderDTO;
    /** Loads the order again after a 409. */
    reload: () => void;
}

/**
 * `Batalkan Perintah`, the one header action (a secondary action, DS-B03). The server computes `can_cancel` for the caller
 * (creator, effective create key, status, window start, no act-as session, S10); the client never decides it. A lost answer
 * shows `Kirim Ulang` with the same key (FS12, DS-M07).
 */
export function OvertimeOrderActions({ order, reload }: Props) {
    const cancel = useActionOvertimeCancel(useOvertimeCancelSlot(), order.id);
    const setErr = useSetAtom(errorAtom);
    const [asking, setAsking] = useState(false);

    const run = async (send: () => ReturnType<typeof cancel.submit>) => {
        try {
            await send();
        } catch (error) {
            if (error instanceof ApiOutcomeUnknownError && error.reason === "identity") return setErr({ message: SESSION_CHANGED_MESSAGE });
            // An uncertain outcome keeps the attempt: the bar now shows `Kirim Ulang`.
            if (classifyMutationOutcome(error) === "uncertain") return;
            cancel.settle();
            if (error instanceof ApiClientError && error.status === 409 && apiErrorCode(error) !== "IDEMPOTENCY_CONFLICT") {
                setErr({ message: apiErrorCode(error) === "ORDER_STARTED" ? STARTED_MESSAGE : ORDER_CHANGED_MESSAGE });
                reload();
                return;
            }
            setErr({ message: error instanceof Error && error.message ? error.message : FAILED_MESSAGE });
        }
    };

    if (cancel.uncertain) {
        return (
            <Button type="button" variant="outline" disabled={cancel.isSaving} onClick={() => void run(cancel.resend)}>
                {cancel.isSaving ? "Mengirim..." : "Kirim Ulang"}
            </Button>
        );
    }
    if (!order.can_cancel) return null;

    return (
        <>
            <Button type="button" variant="outline" disabled={cancel.isSaving || cancel.lockedByOther} onClick={() => setAsking(true)}>
                Batalkan Perintah
            </Button>
            <ConfirmDialog
                open={asking}
                onOpenChange={setAsking}
                title={`Batalkan perintah lembur ${order.employee_name}, ${formatLongRange(order.work_date, null)}?`}
                description="Perintah yang dibatalkan tidak dapat dikembalikan. Anda dapat membuat perintah baru."
                confirmLabel="Batalkan Perintah"
                cancelLabel="Kembali"
                variant="destructive"
                onConfirm={async () => {
                    setAsking(false);
                    await run(() => cancel.submit({ id: order.id, body: { expected_version: order.row_version } }));
                }}
            />
        </>
    );
}
