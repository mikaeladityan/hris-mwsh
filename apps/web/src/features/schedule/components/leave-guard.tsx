import { useRef } from "react";
import { useBlocker } from "@tanstack/react-router";
import { ConfirmDialog } from "@/components/ui/dialog/dialog.confirm";

interface LeaveGuardOptions {
    /** The form holds changed data. */
    dirty: boolean;
    /** The outcome of the last save is not known (DS-M07). */
    uncertain: boolean;
    /** A save runs now. */
    saving: boolean;
}

/**
 * DS-O05: ask before an in-app leave or a tab close drops changed data. An uncertain outcome or a running save asks too.
 * Set `leaving.current = true` before a leave that the page starts itself (after a save, or "Batal" of a clean form).
 */
export function useLeaveGuard({ dirty, uncertain, saving }: LeaveGuardOptions) {
    const leaving = useRef(false);
    const blocker = useBlocker({
        shouldBlockFn: () => (dirty || uncertain || saving) && !leaving.current,
        enableBeforeUnload: dirty || uncertain,
        withResolver: true,
    });
    return { leaving, blocker, blocked: blocker.status === "blocked" };
}

type LeaveGuard = ReturnType<typeof useLeaveGuard>;

/** The question of the guard: "Buang perubahan?" with a text for the uncertain outcome. */
export function LeaveGuardDialog({ guard, uncertain }: { guard: LeaveGuard; uncertain: boolean }) {
    const { leaving, blocker, blocked } = guard;
    return (
        <ConfirmDialog
            open={blocked}
            onOpenChange={(open) => {
                if (!open && !leaving.current && blocked) blocker.reset?.();
            }}
            title="Buang perubahan?"
            description={uncertain ? "Hasil simpan belum pasti. Jika Anda pergi, periksa data sebelum membuat ulang." : "Perubahan yang belum disimpan akan hilang."}
            confirmLabel="Buang"
            variant="destructive"
            onConfirm={() => {
                leaving.current = true;
                blocker.proceed?.();
            }}
        />
    );
}
