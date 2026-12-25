import { createContext, useContext, useState } from "react";
import { useSetAtom } from "jotai";
import { Alert, AlertDescription } from "@/components/ui/alert";
import { Button } from "@/components/ui/button";
import { ConfirmDialog } from "@/components/ui/dialog/dialog.confirm";
import type { CommandOutcomeResult } from "@/hooks/use-command-outcome";
import { ApiOutcomeUnknownError } from "@/lib/api-error";
import type { LeaveTypeDTO, ResponseLeaveTypeDTO } from "@/lib/contract-types";
import { classifyMutationOutcome } from "@/lib/mutation-outcome";
import { errorAtom } from "@/shared/store";
import { SESSION_CHANGED_MESSAGE } from "@/hooks/use-submit-flow";
import { useActionLeaveTypeToggle, useLeaveTypeToggleSlot, type LeaveTypeToggleCommand, type LeaveTypeToggleSlot } from "../use.leave";

const FAILED_MESSAGE = "Status jenis cuti belum berubah. Coba lagi.";

/**
 * The slot of the whole list. One slot lives above the table, so an attempt with a lost answer survives a change of the filter
 * or the page that removes its row (FS12, DS-M07). Without a provider each row keeps its own slot.
 */
export const LeaveTypeToggleSlotContext = createContext<LeaveTypeToggleSlot | null>(null);

type ToggleWrite = ReturnType<typeof useActionLeaveTypeToggle>;

/** Runs one send or resend and shows the failure: a lost answer keeps the attempt, a confirmed failure lets it go. */
function useToggleRunner(write: ToggleWrite) {
    const setErr = useSetAtom(errorAtom);
    return async (send: () => Promise<CommandOutcomeResult<ResponseLeaveTypeDTO>>) => {
        try {
            await send();
        } catch (error) {
            if (error instanceof ApiOutcomeUnknownError && error.reason === "identity") return setErr({ message: SESSION_CHANGED_MESSAGE });
            // An uncertain outcome keeps the attempt: `Kirim Ulang` shows.
            if (classifyMutationOutcome(error) === "uncertain") return;
            write.settle();
            setErr({ message: error instanceof Error && error.message ? error.message : FAILED_MESSAGE });
        }
    };
}

/**
 * The row action of a type (leave ui.md → Leave types): `Nonaktifkan` asks first, `Aktifkan` does not. A lost answer shows
 * `Kirim Ulang`, which sends the stored attempt again with the same key (FS12, DS-M07). The caller mounts it only for a user
 * with `master-data:manage` and all-company access; the API stays the authority (FS01).
 */
export function LeaveTypeToggle({ type }: { type: LeaveTypeDTO }) {
    const sharedSlot = useContext(LeaveTypeToggleSlotContext);
    const ownSlot = useLeaveTypeToggleSlot();
    const write = useActionLeaveTypeToggle(sharedSlot ?? ownSlot, type.id);
    const run = useToggleRunner(write);
    const [asking, setAsking] = useState(false);
    const send = (active: boolean) => run(() => write.submit({ id: type.id, active, name: type.name }));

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

interface ResendBarProps {
    slot: LeaveTypeToggleSlot;
    command: LeaveTypeToggleCommand;
}

function ResendBar({ slot, command }: ResendBarProps) {
    const write = useActionLeaveTypeToggle(slot, command.id);
    const run = useToggleRunner(write);
    return (
        <Alert>
            <AlertDescription className="flex flex-wrap items-center justify-between gap-2">
                Hasil perubahan status jenis cuti "{command.name}" ({command.active ? "Aktifkan" : "Nonaktifkan"}) belum pasti. Kirim ulang
                permintaan yang sama.
                <Button type="button" variant="outline" size="sm" disabled={write.isSaving} onClick={() => void run(write.resend)}>
                    {write.isSaving ? "Menyimpan..." : "Kirim Ulang"}
                </Button>
            </AlertDescription>
        </Alert>
    );
}

/** The `Kirim Ulang` of a lost answer, outside the table: the row can be gone after a filter or page change (FS12, DS-M07). */
export function LeaveTypeResendNotice({ slot }: { slot: LeaveTypeToggleSlot }) {
    const held = slot.attempt;
    if (!held || held.phase !== "uncertain") return null;
    return <ResendBar slot={slot} command={held.payload} />;
}
