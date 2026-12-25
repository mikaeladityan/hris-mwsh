import { useMemo, useState, type FormEvent } from "react";
import { zodResolver } from "@hookform/resolvers/zod";
import { useQueryClient } from "@tanstack/react-query";
import { QUIET_HOURS_KEY } from "@hris/shared/settings/quiet-hours.schema";
import { format } from "date-fns";
import { useSetAtom } from "jotai";
import { Controller, useForm } from "react-hook-form";
import { Alert, AlertDescription } from "@/components/ui/alert";
import { Button } from "@/components/ui/button";
import { ConfirmDialog } from "@/components/ui/dialog/dialog.confirm";
import { DatePickerForm } from "@/components/ui/form/date-picker";
import { EnhancedCreatableCombobox } from "@/components/ui/form/createable.combobox";
import { Form } from "@/components/ui/form/main";
import { TextareaForm } from "@/components/ui/form/text.area";
import { TimeInputForm } from "@/components/ui/form/time-input";
import { Label } from "@/components/ui/label";
import { Skeleton } from "@/components/ui/skeleton";
import { Switch } from "@/components/ui/switch";
import { invalidateKeys } from "@/features/rbac/rbac-keys";
import { UncertainOutcomeNotice } from "@/features/settings/components/uncertain-outcome";
import { useFormParameterVersion, useParameterDetail, type VersionSlot } from "@/features/settings/parameter/use.parameter";
import { SESSION_CHANGED_MESSAGE, writeAnswer } from "@/features/settings/settings-command";
import { SETTINGS_KEYS } from "@/features/settings/settings-keys";
import { ACT_AS_BLOCKED_MESSAGE, ApiClientError, apiErrorCode } from "@/lib/api-error";
import { errorAtom } from "@/shared/store";
import { QuietHoursFormSchema, type QuietHoursFormInput } from "../quiet-hours-form.schema";
import { parseQuietHoursValue, splitQuietHoursIssues, toQuietHoursBody, type QuietHoursValue } from "../quiet-hours.labels";
import { canUseZoneName, quietHoursZoneOptions } from "../quiet-hours-zones";
import { QuietHoursImpact } from "./quiet-hours-impact";

const DATE_PATTERN = /^\d{4}-\d{2}-\d{2}$/;
const FORBIDDEN_MESSAGE = "Anda tidak punya akses untuk mengubah jam tenang.";

const DEFAULT_VALUE: QuietHoursValue = { enabled: false, start: "22:00", end: "06:00", time_zone: "Asia/Jakarta" };

/**
 * Region "Form": the maker form. It waits for the catalog entry (the earliest start date) before it mounts the fields.
 * The attempt slot comes from the page, which stays mounted when a read fails, so a lost answer keeps its key and
 * body for "Kirim Ulang" (FS12).
 */
export function QuietHoursForm({ current, slot }: { current: QuietHoursValue | null; slot: VersionSlot }) {
    const detail = useParameterDetail(QUIET_HOURS_KEY);
    if (detail.isLoading) return <Skeleton className="h-72 w-full" />;
    if (detail.isError || !detail.data) {
        return (
            <Alert variant="destructive">
                <AlertDescription className="flex flex-wrap items-center gap-3">
                    <span>Form gagal dimuat.</span>
                    <Button type="button" variant="outline" size="sm" onClick={() => void detail.refetch()}>
                        Coba Lagi
                    </Button>
                </AlertDescription>
            </Alert>
        );
    }
    return <QuietHoursFormBody current={current} earliest={detail.data.earliest_effective_from} slot={slot} />;
}

function QuietHoursFormBody({ current, earliest, slot }: { current: QuietHoursValue | null; earliest: string; slot: VersionSlot }) {
    const qc = useQueryClient();
    const setError = useSetAtom(errorAtom);
    const write = useFormParameterVersion(slot);
    const [formMessage, setFormMessage] = useState<string | null>(null);
    const [confirmReset, setConfirmReset] = useState(false);
    const zoneOptions = useMemo(() => quietHoursZoneOptions(), []);

    const base = current ?? DEFAULT_VALUE;
    const restored = parseQuietHoursValue(write.attempt?.payload.body.value);
    const initial: QuietHoursFormInput = {
        ...(restored ?? base),
        effective_from: write.attempt?.payload.body.effective_from ?? earliest,
        reason: write.attempt?.payload.body.reason ?? "",
    };
    const form = useForm<QuietHoursFormInput>({ resolver: zodResolver(QuietHoursFormSchema), defaultValues: initial });
    const { errors, isDirty } = form.formState;
    const effectiveFrom = form.watch("effective_from");
    const impactDate = DATE_PATTERN.test(effectiveFrom) ? effectiveFrom : null;

    const reportError = (error: unknown) => {
        const answer = writeAnswer(error);
        if (answer === "uncertain") return;
        if (answer === "identity") return setError({ message: SESSION_CHANGED_MESSAGE, details: [] });
        write.settle();
        const issues = splitQuietHoursIssues(error);
        if (issues) {
            for (const field of issues.fields) form.setError(field.name, { type: "server", message: field.message });
            if (issues.form.length > 0) setFormMessage(issues.form.join(" "));
            return;
        }
        if (error instanceof ApiClientError) {
            if (apiErrorCode(error) === "ACT_AS_BLOCKED") return setError({ message: ACT_AS_BLOCKED_MESSAGE, details: [] });
            if (error.status === 403) return setError({ message: FORBIDDEN_MESSAGE, details: [] });
            if (error.status === 409) {
                invalidateKeys(qc, [SETTINGS_KEYS.parameter]);
                return setError({ message: "Data berubah saat Anda menyimpan. Periksa nilai terbaru, lalu coba lagi.", details: [] });
            }
        }
        setError({ message: error instanceof Error ? error.message : "Jam tenang gagal disimpan. Coba lagi.", details: [] });
    };

    const run = async (send: () => ReturnType<typeof write.resend>, saved?: QuietHoursFormInput) => {
        setFormMessage(null);
        try {
            const outcome = await send();
            if (outcome.sent && saved) form.reset({ ...saved, reason: "" });
        } catch (error) {
            reportError(error);
        }
    };

    const uncertain = write.uncertain;
    const submitForm = form.handleSubmit((values) =>
        run(() => write.submit({ key: QUIET_HOURS_KEY, body: toQuietHoursBody(values) }), values),
    );
    // An uncertain form resends the stored attempt with the same key; the fields stay read-only. A successful
    // resend resets the form from the payload that was sent, not from the fields (the attempt is gone by then).
    const onSubmit = (event: FormEvent) => {
        if (!uncertain) return submitForm(event);
        event.preventDefault();
        const body = write.attempt?.payload.body;
        const sent = parseQuietHoursValue(body?.value);
        return run(write.resend, body && sent ? { ...sent, effective_from: body.effective_from, reason: "" } : undefined);
    };

    const pending = write.isSaving || form.formState.isSubmitting;
    // The fields and "Setel Ulang" stay locked from the click until the answer is certain: a late answer must not
    // overwrite an edit, and a reset must not change what "Kirim Ulang" sends (FS12).
    const locked = pending || uncertain;
    const submitLabel = pending ? "Menyimpan..." : uncertain ? "Kirim Ulang" : "Simpan";
    const resetToCurrent = () => {
        form.reset({ ...base, effective_from: earliest, reason: "" });
        setFormMessage(null);
        setConfirmReset(false);
    };

    return (
        <Form methods={form} noValidate onSubmit={onSubmit} className="flex flex-col gap-5">
            {uncertain && <UncertainOutcomeNotice onCheck={() => void write.periksaData()} />}
            {formMessage && (
                <Alert variant="destructive">
                    <AlertDescription>{formMessage}</AlertDescription>
                </Alert>
            )}
            <fieldset disabled={locked}className="flex flex-col gap-5">
                <section aria-labelledby="quiet-hours-value-heading" className="flex flex-col gap-3 rounded-md border border-border bg-card p-4">
                    <h3 id="quiet-hours-value-heading" className="text-sm font-semibold text-foreground">
                        Nilai
                    </h3>
                    <div className="grid gap-4 sm:grid-cols-2">
                        <Controller
                            name="enabled"
                            control={form.control}
                            render={({ field }) => (
                                <div className="flex items-center gap-3 self-end pb-2 sm:col-span-2">
                                    <Switch id="enabled" checked={field.value === true} onCheckedChange={field.onChange} />
                                    <Label htmlFor="enabled">Aktif</Label>
                                </div>
                            )}
                        />
                        <TimeInputForm name="start" control={form.control} label="Mulai" required step={60} error={errors.start} />
                        <div className="flex flex-col gap-1">
                            <TimeInputForm name="end" control={form.control} label="Selesai" required step={60} error={errors.end} />
                            <p className="text-xs text-muted-foreground">Boleh lewat tengah malam.</p>
                        </div>
                        <EnhancedCreatableCombobox
                            name="time_zone"
                            label="Zona Waktu"
                            required
                            options={zoneOptions}
                            canCreate={canUseZoneName}
                            emptyText="Nama zona waktu tidak valid."
                            placeholder="Pilih zona waktu"
                        />
                    </div>
                </section>
                <section aria-labelledby="quiet-hours-period-heading" className="flex flex-col gap-3 rounded-md border border-border bg-card p-4">
                    <h3 id="quiet-hours-period-heading" className="text-sm font-semibold text-foreground">
                        Periode
                    </h3>
                    <div className="grid gap-4 sm:grid-cols-2">
                        <DatePickerForm
                            name="effective_from"
                            control={form.control}
                            label="Berlaku Mulai"
                            required
                            error={errors.effective_from}
                            isDateDisabled={(date) => format(date, "yyyy-MM-dd") < earliest}
                        />
                        <TextareaForm name="reason" control={form.control} label="Alasan" required maxLength={500} rows={3} error={errors.reason} />
                    </div>
                </section>
            </fieldset>
            <QuietHoursImpact effectiveFrom={impactDate} />
            <div className="flex justify-end gap-2">
                <Button type="button" variant="ghost" disabled={locked} onClick={() => (isDirty ? setConfirmReset(true) : resetToCurrent())}>
                    Setel Ulang
                </Button>
                <Button type="submit" className="font-bold" disabled={pending}>
                    {submitLabel}
                </Button>
            </div>
            <ConfirmDialog
                open={confirmReset}
                onOpenChange={setConfirmReset}
                title="Buang perubahan?"
                description="Perubahan yang belum disimpan akan hilang."
                confirmLabel="Buang"
                onConfirm={resetToCurrent}
            />
        </Form>
    );
}
