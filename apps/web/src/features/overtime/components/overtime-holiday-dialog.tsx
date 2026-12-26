import { useForm } from "react-hook-form";
import { zodResolver } from "@hookform/resolvers/zod";
import { Alert, AlertDescription } from "@/components/ui/alert";
import { Button } from "@/components/ui/button";
import { Dialog, DialogContent, DialogDescription, DialogFooter, DialogHeader, DialogTitle } from "@/components/ui/dialog";
import { Form } from "@/components/ui/form/main";
import { TextareaForm } from "@/components/ui/form/text.area";
import { SubmitFlowNotices } from "@/components/ui/submit-flow-notices";
import { formatDateRange } from "@/features/permohonan/permohonan.format";
import { useSubmitFlow } from "@/hooks/use-submit-flow";
import type { OvertimeHolidayDecisionDTO, OvertimeHolidayWorkRowDTO } from "@/lib/contract-types";
import { guardWrite, holidayConflict, holidayConflictNeedsReload } from "../overtime-conflict";
import { holidayDecisionDefaults, holidayDecisionSchema, toHolidayDecisionBody, type HolidayDecisionFormValues } from "../overtime-holiday.values";
import { formatHolidayUnits } from "../overtime.format";
import { useFormOvertimeHolidayDecision, type OvertimeHolidayDecisionPayload, type OvertimeHolidayDecisionSlot } from "../use.overtime";
import { HOLIDAY_NOT_READY_TEXT } from "./overtime-holiday-columns";

const SAVE_FAILED_MESSAGE = "Keputusan belum tersimpan. Periksa jaringan lalu coba lagi.";

interface Props {
    /** The row as the list shows it now. After a reload the dialog reads the new units and the new `ready`. */
    row: OvertimeHolidayWorkRowDTO;
    decision: OvertimeHolidayDecisionDTO;
    slot: OvertimeHolidayDecisionSlot;
    /** Loads the list row again after `STALE_PROPOSAL` or `REALIZATION_PENDING` (one list call). */
    reload: () => void;
    onClose: () => void;
}

const TITLES: Record<OvertimeHolidayDecisionDTO, string> = { APPROVE: "Setujui Kerja Hari Libur", REFUSE: "Tolak Kerja Hari Libur" };

/**
 * The decision dialog of one holiday work record (overtime ui.md → Holiday work; DS-M02). It reads `proposal_revision` and `ready`
 * from the list row, and sends the revision that the row showed. A record that is not `ready` shows the wait text, and the button
 * stays off. HR cannot edit the credit. The form mounts per open, so each open starts with an empty note.
 */
export function OvertimeHolidayDialog({ row, decision, slot, reload, onClose }: Props) {
    return (
        <Dialog open onOpenChange={(open) => (open ? undefined : onClose())}>
            <DialogContent className="sm:max-w-md">
                <DialogHeader>
                    <DialogTitle>{TITLES[decision]}</DialogTitle>
                    <DialogDescription>
                        {row.employee_name}, {formatDateRange(row.work_date, null)}. Kredit usulan {formatHolidayUnits(row.proposed_units)} ({row.worked_minutes} menit kerja dari{" "}
                        {row.reference_minutes} menit acuan).
                    </DialogDescription>
                </DialogHeader>
                <DecisionForm row={row} decision={decision} slot={slot} reload={reload} onClose={onClose} />
            </DialogContent>
        </Dialog>
    );
}

function DecisionForm({ row, decision, slot, reload, onClose }: Props) {
    const write = guardWrite(useFormOvertimeHolidayDecision(slot, row.id), {
        remap: holidayConflict,
        needsReload: holidayConflictNeedsReload,
        reload,
    });
    const form = useForm<HolidayDecisionFormValues>({ resolver: zodResolver(holidayDecisionSchema(decision)), defaultValues: holidayDecisionDefaults() });
    const flow = useSubmitFlow<HolidayDecisionFormValues, OvertimeHolidayDecisionPayload, OvertimeHolidayWorkRowDTO>({
        form,
        write,
        toCommand: (values) => ({ id: row.id, body: toHolidayDecisionBody(decision, values, row.proposal_revision) }),
        onSent: onClose,
        failedMessage: SAVE_FAILED_MESSAGE,
        unprocessableField: "note",
    });
    const refuse = decision === "REFUSE";
    const waiting = !row.ready;

    return (
        <Form methods={form} noValidate onSubmit={flow.onSubmit} className="flex flex-col gap-4">
            <SubmitFlowNotices flow={flow} />
            {waiting && (
                <Alert>
                    <AlertDescription>{HOLIDAY_NOT_READY_TEXT}</AlertDescription>
                </Alert>
            )}
            <fieldset disabled={flow.readOnly} className="flex flex-col gap-4">
                <TextareaForm
                    name="note"
                    control={form.control}
                    label={refuse ? "Catatan" : "Catatan (opsional)"}
                    placeholder={refuse ? "Alasan penolakan (10 sampai 500 karakter)" : undefined}
                    rows={3}
                    maxLength={500}
                    required={refuse}
                    error={form.formState.errors.note}
                />
            </fieldset>
            <DialogFooter>
                <Button type="button" variant="outline" onClick={onClose} disabled={flow.isSaving}>
                    Kembali
                </Button>
                <Button type="submit" variant={refuse ? "destructive" : "default"} disabled={waiting || flow.isSaving || flow.lockedByOther}>
                    {flow.isSaving ? "Menyimpan..." : flow.uncertain ? "Kirim Ulang" : refuse ? "Tolak" : "Setujui"}
                </Button>
            </DialogFooter>
        </Form>
    );
}
