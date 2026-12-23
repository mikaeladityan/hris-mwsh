import { useState } from "react";
import { Can } from "@/components/auth/can";
import { Button } from "@/components/ui/button";
import { ConfirmDialog } from "@/components/ui/dialog/dialog.confirm";
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from "@/components/ui/select";
import { Textarea } from "@/components/ui/textarea";
import type { ResponseScheduleBoardDTO, ScheduleCellValueDTO, ScheduleFindingDTO } from "@/lib/contract-types";
import { PERMISSIONS } from "@/shared/permissions";
import { ScheduleReasonSchema } from "@hris/shared/schedule/common.schema";
import { newAttemptKey } from "../attempt-key";
import { useActionScheduleRoster } from "../use.schedule-roster-actions";

interface Props {
    board: ResponseScheduleBoardDTO;
    /** The page holds edits that are not saved: `Ajukan` waits (ui.md → Ajukan). */
    dirty: boolean;
    dates: readonly string[];
}

/** The WARN rules that fired in the saved roster, one entry for each rule code (BR15). */
export const firedWarnRules = (board: Pick<ResponseScheduleBoardDTO, "findings">): { rule_code: ScheduleFindingDTO["rule_code"]; message: string }[] => {
    const seen = new Map<ScheduleFindingDTO["rule_code"], string>();
    board.findings.filter((finding) => finding.severity === "WARN").forEach((finding) => seen.has(finding.rule_code) || seen.set(finding.rule_code, finding.message));
    return [...seen].map(([rule_code, message]) => ({ rule_code, message }));
};

const reasonProblem = (value: string): string | null => {
    const result = ScheduleReasonSchema.safeParse(value.trim());
    return result.success ? null : (result.error.issues[0]?.message ?? "Alasan tidak valid");
};

function SubmitDialog({ board }: { board: ResponseScheduleBoardDTO }) {
    const { submit } = useActionScheduleRoster();
    const [open, setOpen] = useState(false);
    const rules = firedWarnRules(board);
    const [reasons, setReasons] = useState<Record<string, string>>({});
    const reasonOf = (code: string) => reasons[code] ?? board.warn_reasons.find((entry) => entry.rule_code === code)?.reason ?? "";
    const blockCount = board.findings.filter((finding) => finding.severity === "BLOCK").length;
    const missing = rules.some((rule) => reasonProblem(reasonOf(rule.rule_code)) !== null);

    return (
        <>
            <Button type="button" onClick={() => setOpen(true)} disabled={board.id === null || board.row_version === null || blockCount > 0}>
                Ajukan
            </Button>
            <ConfirmDialog
                open={open}
                onOpenChange={setOpen}
                title={`Ajukan jadwal mingguan ${board.location.name} untuk ${board.employees.length} karyawan?`}
                description={rules.length > 0 ? "Isi alasan untuk setiap masalah yang perlu dicek." : "Jadwal diperiksa oleh pemberi persetujuan."}
                confirmLabel="Ajukan"
                isPending={submit.isPending}
                confirmDisabled={missing}
                onConfirm={async () => {
                    if (board.id === null || board.row_version === null) return;
                    await submit.mutateAsync({
                        id: board.id,
                        body: { row_version: board.row_version, warn_reasons: rules.map((rule) => ({ rule_code: rule.rule_code, reason: reasonOf(rule.rule_code).trim() })) },
                    });
                    setOpen(false);
                }}
            >
                <ul className="max-h-48 space-y-1 overflow-auto text-xs text-muted-foreground" aria-label="Karyawan di jadwal ini">
                    {board.employees.map((employee) => (
                        <li key={employee.id}>{employee.name}</li>
                    ))}
                </ul>
                {rules.map((rule) => (
                    <div key={rule.rule_code} className="space-y-1.5">
                        <span className="block text-xs font-bold text-muted-foreground">{`Alasan: ${rule.message}`}</span>
                        <Textarea
                            aria-label={`Alasan ${rule.rule_code}`}
                            value={reasonOf(rule.rule_code)}
                            maxLength={500}
                            onChange={(event) => setReasons((current) => ({ ...current, [rule.rule_code]: event.target.value }))}
                        />
                        {reasons[rule.rule_code] !== undefined && reasonProblem(reasons[rule.rule_code] ?? "") && <p className="text-xs text-destructive">{reasonProblem(reasons[rule.rule_code] ?? "")}</p>}
                    </div>
                ))}
            </ConfirmDialog>
        </>
    );
}

function ReturnDialog({ id }: { id: string }) {
    const { giveBack } = useActionScheduleRoster();
    const [open, setOpen] = useState(false);
    const [reason, setReason] = useState("");
    return (
        <>
            <Button type="button" variant="outline" onClick={() => setOpen(true)}>
                Kembalikan
            </Button>
            <ConfirmDialog
                open={open}
                onOpenChange={(next) => {
                    setOpen(next);
                    if (!next) setReason("");
                }}
                title="Kembalikan Jadwal"
                description="Jadwal kembali menjadi Konsep. Tulis alasan untuk pembuat jadwal."
                confirmLabel="Kembalikan"
                isPending={giveBack.isPending}
                confirmDisabled={reasonProblem(reason) !== null}
                onConfirm={async () => {
                    await giveBack.mutateAsync({ id, reason: reason.trim() });
                    setOpen(false);
                }}
            >
                <Textarea aria-label="Alasan" value={reason} maxLength={500} onChange={(event) => setReason(event.target.value)} />
            </ConfirmDialog>
        </>
    );
}

const CORRECTION_KINDS = ["Libur", "WFO", "WFA", "Ikut Pola Kerja"] as const;

/** `Ubah Satu Hari` of a Terkunci head: any date of the period, with a reason (BR18, AC35 to AC38). */
function CorrectionDialog({ board, dates }: { board: ResponseScheduleBoardDTO; dates: readonly string[] }) {
    const { correct } = useActionScheduleRoster();
    const [attempt] = useState(newAttemptKey);
    const [open, setOpen] = useState(false);
    const [employeeId, setEmployeeId] = useState("");
    const [date, setDate] = useState("");
    const [kind, setKind] = useState("");
    const [areaId, setAreaId] = useState("");
    const [reason, setReason] = useState("");
    const toValue = (): ScheduleCellValueDTO | null => {
        if (kind === "") return null;
        if (kind === "Libur") return { kind: "DAY_OFF", shift_code: null };
        if (kind === "Ikut Pola Kerja") return { kind: "FOLLOW_PATTERN", shift_code: null };
        // The area belongs to WFA only and is optional (BR49): WFO never carries one, even after the user chose an area and changed the mode.
        if (kind === "WFA") return { kind: "WORK_MODE", shift_code: null, work_mode: "WFA", ...(areaId !== "" ? { wfa_area_id: areaId } : {}) };
        if (kind === "WFO") return { kind: "WORK_MODE", shift_code: null, work_mode: "WFO" };
        return { kind: "SHIFT", shift_code: kind };
    };
    const value = toValue();
    const reset = () => {
        setEmployeeId("");
        setDate("");
        setKind("");
        setAreaId("");
        setReason("");
    };
    return (
        <>
            <Button type="button" variant="outline" onClick={() => setOpen(true)}>
                Ubah Satu Hari
            </Button>
            <ConfirmDialog
                open={open}
                onOpenChange={(next) => {
                    setOpen(next);
                    if (!next) reset();
                }}
                title="Ubah Satu Hari"
                description="Ubah satu hari pada jadwal yang terkunci. Tulis alasan perubahan."
                confirmLabel="Ubah"
                isPending={correct.isPending}
                confirmDisabled={employeeId === "" || date === "" || value === null || reasonProblem(reason) !== null}
                onConfirm={async () => {
                    if (board.id === null || value === null) return;
                    const content = { employee_id: employeeId, work_date: date, value, reason: reason.trim() };
                    await correct.mutateAsync({ id: board.id, body: { idempotency_key: attempt.keyFor({ id: board.id, ...content }), ...content } });
                    attempt.reset();
                    setOpen(false);
                }}
            >
                <Select value={employeeId} onValueChange={setEmployeeId}>
                    <SelectTrigger aria-label="Karyawan">
                        <SelectValue placeholder="Karyawan" />
                    </SelectTrigger>
                    <SelectContent>
                        {board.employees.map((employee) => (
                            <SelectItem key={employee.id} value={employee.id}>
                                {employee.name}
                            </SelectItem>
                        ))}
                    </SelectContent>
                </Select>
                <Select value={date} onValueChange={setDate}>
                    <SelectTrigger aria-label="Tanggal">
                        <SelectValue placeholder="Tanggal" />
                    </SelectTrigger>
                    <SelectContent>
                        {dates.map((entry) => (
                            <SelectItem key={entry} value={entry}>
                                {entry}
                            </SelectItem>
                        ))}
                    </SelectContent>
                </Select>
                <Select value={kind} onValueChange={setKind}>
                    <SelectTrigger aria-label="Nilai">
                        <SelectValue placeholder="Nilai" />
                    </SelectTrigger>
                    <SelectContent>
                        {board.shifts.map((shift) => (
                            <SelectItem key={shift.code} value={shift.code}>
                                {shift.code}
                            </SelectItem>
                        ))}
                        {CORRECTION_KINDS.map((entry) => (
                            <SelectItem key={entry} value={entry}>
                                {entry}
                            </SelectItem>
                        ))}
                    </SelectContent>
                </Select>
                {kind === "WFA" && board.wfa_areas.length > 0 && (
                    <Select value={areaId} onValueChange={setAreaId}>
                        <SelectTrigger aria-label="Area WFA">
                            <SelectValue placeholder="Area WFA (opsional)" />
                        </SelectTrigger>
                        <SelectContent>
                            {board.wfa_areas.map((area) => (
                                <SelectItem key={area.id} value={area.id}>
                                    {area.name}
                                </SelectItem>
                            ))}
                        </SelectContent>
                    </Select>
                )}
                <Textarea aria-label="Alasan perubahan" value={reason} maxLength={500} onChange={(event) => setReason(event.target.value)} />
            </ConfirmDialog>
        </>
    );
}

function ConfirmAction({ label, title, description, run, pending, primary }: { label: string; title: string; description: string; run: () => Promise<unknown>; pending: boolean; primary?: boolean }) {
    const [open, setOpen] = useState(false);
    return (
        <>
            <Button type="button" variant={primary ? "default" : "outline"} onClick={() => setOpen(true)}>
                {label}
            </Button>
            <ConfirmDialog
                open={open}
                onOpenChange={setOpen}
                title={title}
                description={description}
                confirmLabel={label}
                isPending={pending}
                onConfirm={async () => {
                    await run();
                    setOpen(false);
                }}
            />
        </>
    );
}

/**
 * The state buttons of the footer. One primary action for each state (DS-B01): `Simpan Konsep` while edits are unsaved, then
 * `Ajukan`; `Setujui` for an approver; `Kunci Jadwal` for the lock key; `Buat Revisi` on a Terkunci head.
 */
export function RosterStateActions({ board, dirty, dates }: Props) {
    const { approve, lock, revise } = useActionScheduleRoster();
    const [reviseAttempt] = useState(newAttemptKey);
    const id = board.id;
    if (id === null || board.status === "DRAFT") {
        return (
            <Can perm={PERMISSIONS.schedule.rosterManage}>
                {id !== null && !dirty ? <SubmitDialog board={board} /> : id !== null ? <span className="self-center text-xs text-muted-foreground">Simpan perubahan dulu</span> : null}
            </Can>
        );
    }
    return (
        <>
            {board.status === "SUBMITTED" && (
                <Can perm={PERMISSIONS.schedule.rosterApprove}>
                    <ReturnDialog id={id} />
                    <ConfirmAction label="Setujui" title="Setujui jadwal mingguan?" description="Jadwal disetujui dan siap dikunci." pending={approve.isPending} run={() => approve.mutateAsync({ id })} primary />
                </Can>
            )}
            {board.status === "APPROVED" && (
                <Can perm={PERMISSIONS.schedule.rosterLock}>
                    <ConfirmAction label="Kunci Jadwal" title="Kunci jadwal mingguan?" description="Jadwal yang terkunci hanya berubah lewat Ubah Satu Hari atau revisi." pending={lock.isPending} run={() => lock.mutateAsync({ id })} primary />
                </Can>
            )}
            {board.status === "LOCKED" && (
                <Can perm={PERMISSIONS.schedule.rosterLock}>
                    <CorrectionDialog board={board} dates={dates} />
                    {board.is_current !== false && (
                        <ConfirmAction label="Buat Revisi" title="Buat revisi jadwal?" description="Revisi baru dibuat sebagai Konsep dari jadwal yang terkunci." pending={revise.isPending} run={async () => {
                                const revised = await revise.mutateAsync({ id, key: reviseAttempt.keyFor({ id }) });
                                reviseAttempt.reset();
                                return revised;
                            }} primary />
                    )}
                </Can>
            )}
        </>
    );
}
