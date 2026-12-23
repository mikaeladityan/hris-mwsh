import { useState } from "react";
import { ConfirmDialog } from "@/components/ui/dialog/dialog.confirm";
import { DatePickerField } from "@/components/ui/form/date-picker";
import { Textarea } from "@/components/ui/textarea";
import type { ResponseScheduleAssignmentDTO } from "@/lib/contract-types";
import { useActionScheduleAssignment } from "../use.schedule-form";

const REASON_MAX = 500;

interface Props {
    /** The row that the dialog acts on. `null` closes the dialog. */
    target: ResponseScheduleAssignmentDTO | null;
    onClose: () => void;
}

/** "Akhiri": the first day that the assignment no longer applies (AC56). The API refuses a date that has begun (422). */
export function AssignmentEndDialog({ target, onClose }: Props) {
    const { end } = useActionScheduleAssignment();
    const [validUntil, setValidUntil] = useState("");

    return (
        <ConfirmDialog
            open={target !== null}
            onOpenChange={(open) => {
                if (open) return;
                setValidUntil("");
                onClose();
            }}
            title="Akhiri Penetapan"
            description={target ? `Pilih hari pertama penetapan "${target.pattern.name}" tidak berlaku lagi. Tanggal ini belum boleh mulai.` : ""}
            confirmLabel="Akhiri"
            isPending={end.isPending}
            confirmDisabled={validUntil === ""}
            onConfirm={async () => {
                if (target) await end.mutateAsync({ id: target.id, valid_until: validUntil });
            }}
        >
            <div className="space-y-1.5">
                <span className="block text-xs font-bold text-muted-foreground">Berlaku Sampai</span>
                <DatePickerField aria-label="Berlaku Sampai" value={validUntil} onChange={setValidUntil} />
            </div>
        </ConfirmDialog>
    );
}

/** "Batalkan": only an assignment that has not begun (AC56); the API answers 422 for a begun one. The reason is required. */
export function AssignmentCancelDialog({ target, onClose }: Props) {
    const { cancel } = useActionScheduleAssignment();
    const [reason, setReason] = useState("");

    return (
        <ConfirmDialog
            open={target !== null}
            onOpenChange={(open) => {
                if (open) return;
                setReason("");
                onClose();
            }}
            title="Batalkan Penetapan"
            description={target ? `Penetapan "${target.pattern.name}" belum mulai berlaku. Setelah dibatalkan, penetapan ini tidak berlaku.` : ""}
            confirmLabel="Batalkan Penetapan"
            variant="destructive"
            isPending={cancel.isPending}
            confirmDisabled={reason.trim() === ""}
            onConfirm={async () => {
                if (target) await cancel.mutateAsync({ id: target.id, reason: reason.trim() });
            }}
        >
            <div className="space-y-1.5">
                <label htmlFor="assignment-cancel-reason" className="block text-xs font-bold text-muted-foreground">
                    Alasan
                </label>
                <Textarea id="assignment-cancel-reason" value={reason} maxLength={REASON_MAX} onChange={(event) => setReason(event.target.value)} />
            </div>
        </ConfirmDialog>
    );
}
