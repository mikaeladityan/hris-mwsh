import { useState } from "react";
import { useSetAtom } from "jotai";
import { Button } from "@/components/ui/button";
import { ConfirmDialog } from "@/components/ui/dialog/dialog.confirm";
import type { CommandOutcomeResult } from "@/hooks/use-command-outcome";
import { ApiOutcomeUnknownError } from "@/lib/api-error";
import type { LeaveTypeDTO, ResponseLeaveTypeDTO } from "@/lib/contract-types";
import { classifyMutationOutcome } from "@/lib/mutation-outcome";
import { errorAtom } from "@/shared/store";
import { SESSION_CHANGED_MESSAGE } from "@/hooks/use-submit-flow";
import { useActionLeaveTypeToggle, useLeaveTypeToggleSlot } from "../use.leave";

const FAILED_MESSAGE = "Status jenis cuti belum berubah. Coba lagi.";

/**
 * The row action of a type (leave ui.md → Leave types): `Nonaktifkan` asks first, `Aktifkan` does not. The attempt slot lives in
 * this row. A lost answer shows `Kirim Ulang`, which sends the stored attempt again with the same key (FS12, DS-M07). The caller
 * mounts it only for a user with `master-data:manage` and all-company access; the API stays the authority (FS01).
 */
export function LeaveTypeToggle({ type }: { type: LeaveTypeDTO }) {
    const slot = useLeaveTypeToggleSlot();
    const write = useActionLeaveTypeToggle(slot, type.id);
    const setErr = useSetAtom(errorAtom);
    const [asking, setAsking] = useState(false);

    const run = async (send: () => Promise<CommandOutcomeResult<ResponseLeaveTypeDTO>>) => {
        try {
            await send();
        } catch (error) {
            if (error instanceof ApiOutcomeUnknownError && error.reason === "identity") return setErr({ message: SESSION_CHANGED_MESSAGE });
            // An uncertain outcome keeps the attempt: the row now shows `Kirim Ulang`.
            if (classifyMutationOutcome(error) === "uncertain") return;
            write.settle();
            setErr({ message: error instanceof Error && error.message ? error.message : FAILED_MESSAGE });
        }
    };
    const send = (active: boolean) => run(() => write.submit({ id: type.id, active }));

    if (write.uncertain) {
        return (
            <Button type="button" variant="ghost" size="sm" disabled={write.isSaving} onClick={() => void run(write.resend)}>
                {write.isSaving ? "Menyimpan..." : "Kirim Ulang"}
            </Button>
        );
    }

    if (!type.active) {
        return (
            <Button type="button" variant="ghost" size="sm" disabled={write.isSaving || write.lockedByOther} onClick={() => void send(true)}>
                Aktifkan
            </Button>
        );
    }

    return (
        <>
            <Button type="button" variant="ghost" size="sm" disabled={write.isSaving || write.lockedByOther} onClick={() => setAsking(true)}>
                Nonaktifkan
            </Button>
            <ConfirmDialog
                open={asking}
                onOpenChange={setAsking}
                title="Nonaktifkan jenis cuti?"
                description={`Jenis "${type.name}" tidak bisa dipilih untuk permohonan baru. Permohonan yang sudah berjalan tidak berubah.`}
                confirmLabel="Nonaktifkan"
                variant="destructive"
                onConfirm={async () => {
                    setAsking(false);
                    await send(false);
                }}
            />
        </>
    );
}
