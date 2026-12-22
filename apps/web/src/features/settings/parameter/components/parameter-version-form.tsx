import { useEffect, useMemo, useRef, useState, type FormEvent } from "react";
import { zodResolver } from "@hookform/resolvers/zod";
import { useQueryClient } from "@tanstack/react-query";
import { Link, useBlocker, useNavigate } from "@tanstack/react-router";
import { format } from "date-fns";
import { useSetAtom } from "jotai";
import { ChevronLeft } from "lucide-react";
import { useForm, type FieldError } from "react-hook-form";
import { Alert, AlertDescription } from "@/components/ui/alert";
import { Button } from "@/components/ui/button";
import { ConfirmDialog } from "@/components/ui/dialog/dialog.confirm";
import { DatePickerForm } from "@/components/ui/form/date-picker";
import { Form } from "@/components/ui/form/main";
import { TextareaForm } from "@/components/ui/form/text.area";
import { Skeleton } from "@/components/ui/skeleton";
import { usePermissions } from "@/features/auth/use.permissions";
import { invalidateKeys } from "@/features/rbac/rbac-keys";
import { ACT_AS_BLOCKED_MESSAGE, ApiClientError, apiErrorCode } from "@/lib/api-error";
import type { QuerySettingsImpactDTO, ResponseSettingsParameterDetailDTO, ResponseSettingsVersionDTO } from "@/lib/contract-types";
import { handleApiFormError } from "@/lib/utils/error";
import { PERMISSIONS } from "@/shared/permissions";
import { errorAtom } from "@/shared/store";
import type { CommandOutcomeResult } from "@/hooks/use-command-outcome";
import { CloseUncertainDialog, UncertainOutcomeNotice } from "@/features/settings/components/uncertain-outcome";
import { SESSION_CHANGED_MESSAGE, writeAnswer } from "@/features/settings/settings-command";
import { SETTINGS_KEYS } from "@/features/settings/settings-keys";
import { allowedScopeLevels, buildValueFields, emptyValue, valueToForm } from "../parameter-value";
import {
    isSettingsChange,
    useFormParameterVersion,
    useParameterDetail,
    useParameterVersions,
    useParameterVersionSlot,
    type VersionSlot,
    type VersionWriteResult,
} from "../use.parameter";
import { createVersionFormSchema, toVersionRequest, type VersionFormValues } from "../version-form.schema";
import { VersionImpact } from "./version-impact";
import { VersionScopeFields } from "./version-scope-fields";
import { VersionValueFields } from "./version-value-fields";

const DATE_PATTERN = /^\d{4}-\d{2}-\d{2}$/;
const SCOPE_FORBIDDEN_MESSAGE = "Level ini hanya untuk akun dengan akses semua perusahaan. Pilih Level Perusahaan atau Lokasi.";

interface Props {
    paramKey: string;
    /** Set for the correction of a future version (`…/$versionId/edit`). */
    versionId?: string;
}

/** Version form page, create or correct mode. It waits for the catalog entry (and the version) before it mounts the form. */
export function ParameterVersionForm({ paramKey, versionId }: Props) {
    const detail = useParameterDetail(paramKey);
    // The attempt lives here: this component stays mounted while the terminal reads below hide the form (FS12).
    const slot = useParameterVersionSlot();
    const scheduled = useParameterVersions(paramKey, { status: "scheduled" }, versionId !== undefined);
    const loaded = (scheduled.data?.pages ?? []).flatMap((page) => page.items);
    const existing = versionId ? loaded.find((version) => version.id === versionId) : undefined;
    const searchMore = versionId !== undefined && !existing && scheduled.hasNextPage;

    useEffect(() => {
        if (searchMore) void scheduled.fetchNextPage();
    }, [searchMore, scheduled]);

    if (detail.isLoading || (versionId && (scheduled.isLoading || searchMore))) return <Skeleton className="h-96 w-full" />;
    if (detail.isError || !detail.data) {
        return (
            <Alert variant="destructive">
                <AlertDescription>Parameter gagal dimuat. Muat ulang halaman, lalu coba lagi.</AlertDescription>
            </Alert>
        );
    }
    if (versionId && !existing) {
        return (
            <Alert variant="warning">
                <AlertDescription>Versi tidak ditemukan atau sudah tidak terjadwal.</AlertDescription>
            </Alert>
        );
    }
    return <VersionFormBody paramKey={paramKey} detail={detail.data} existing={existing} slot={slot} />;
}

function VersionFormBody({
    paramKey,
    detail,
    existing,
    slot,
}: {
    paramKey: string;
    detail: ResponseSettingsParameterDetailDTO;
    existing?: ResponseSettingsVersionDTO;
    slot: VersionSlot;
}) {
    const navigate = useNavigate();
    const qc = useQueryClient();
    const setError = useSetAtom(errorAtom);
    const { has } = usePermissions();
    const write = useFormParameterVersion(slot);
    const [formMessage, setFormMessage] = useState<string | null>(null);
    const [confirmClose, setConfirmClose] = useState(false);
    const leaving = useRef(false);

    const levels = useMemo(() => allowedScopeLevels(detail.scope_levels, has(PERMISSIONS.company.accessAll)), [detail.scope_levels, has]);
    const valueSchema = detail.value_schema;
    const fields = useMemo(() => buildValueFields(valueSchema), [valueSchema]);
    const schema = useMemo(() => createVersionFormSchema(valueSchema), [valueSchema]);

    // An attempt in the slot (the form mounts again after a terminal read) shows its values again.
    const restored = write.attempt?.payload.body;
    const form = useForm<VersionFormValues>({
        resolver: zodResolver(schema),
        defaultValues: restored
            ? {
                  scope_level: restored.scope_level,
                  scope_id: restored.scope_id ?? "",
                  value: valueToForm(valueSchema, restored.value),
                  effective_from: restored.effective_from,
                  reason: restored.reason,
              }
            : existing
            ? {
                  scope_level: existing.scope.level,
                  scope_id: existing.scope.id ?? "",
                  value: valueToForm(valueSchema, existing.value),
                  effective_from: existing.effective_from,
                  reason: "",
              }
            : {
                  scope_level: levels[0] ?? "global", // the form shows only when `levels` is not empty
                  scope_id: "",
                  value: emptyValue(valueSchema),
                  effective_from: detail.earliest_effective_from,
                  reason: "",
              },
    });
    const { errors, isDirty } = form.formState;
    const [level, scopeId, effectiveFrom] = form.watch(["scope_level", "scope_id", "effective_from"]);

    const impactQuery = useMemo<QuerySettingsImpactDTO | null>(() => {
        if (!DATE_PATTERN.test(effectiveFrom)) return null;
        if (level !== "global" && scopeId === "") return null;
        return {
            scope_level: level,
            ...(scopeId ? { scope_id: scopeId } : {}),
            effective_from: effectiveFrom,
            ...(existing ? { version_id: existing.id } : {}),
        };
    }, [level, scopeId, effectiveFrom, existing]);

    // DS-O05: ask before in-app navigation or a tab close drops changed data. While the outcome is uncertain (DS-M07)
    // or the send runs, a leave is blocked too, and the question is the uncertain-outcome one, never "Buang".
    const uncertain = write.uncertain;
    const blocker = useBlocker({
        shouldBlockFn: () => (isDirty || uncertain || write.isSaving) && !leaving.current,
        enableBeforeUnload: isDirty || uncertain,
        withResolver: true,
    });
    const leaveBlocked = blocker.status === "blocked";

    const backToDetail = () => {
        leaving.current = true;
        void navigate({ to: "/system-settings/parameters/$key", params: { key: paramKey }, search: { section: "versions" } });
    };

    // One close flow for "Batal" and the route blocker: while uncertain, closing asks the question and keeps the attempt.
    const requestClose = () => {
        if (write.isSaving) return;
        if (uncertain) setConfirmClose(true);
        else backToDetail();
    };
    const closeAnyway = () => {
        if (leaveBlocked) {
            leaving.current = true;
            blocker.proceed?.();
        } else backToDetail();
    };

    const reportError = (error: unknown) => {
        const answer = writeAnswer(error);
        if (answer === "uncertain") return;
        if (answer === "identity") return setError({ message: SESSION_CHANGED_MESSAGE, details: [] });
        write.settle();
        const messages: string[] = [];
        if (handleApiFormError(error, form.setError, { onUnmappedIssue: (message) => messages.push(message) })) {
            if (messages.length > 0) setFormMessage(messages.join(" "));
            return;
        }
        if (error instanceof ApiClientError) {
            if (apiErrorCode(error) === "ACT_AS_BLOCKED") return setError({ message: ACT_AS_BLOCKED_MESSAGE, details: [] });
            if (error.status === 403) return form.setError("scope_level", { type: "server", message: SCOPE_FORBIDDEN_MESSAGE });
            if (error.status === 404) return setError({ message: "Target tidak ditemukan atau di luar akses Anda.", details: [] });
            if (error.status === 409) {
                invalidateKeys(qc, [SETTINGS_KEYS.parameter]);
                return setError({ message: "Data berubah saat Anda menyimpan. Periksa daftar versi, lalu coba lagi.", details: [] });
            }
        }
        setError({ message: error instanceof Error ? error.message : "Versi gagal disimpan. Coba lagi.", details: [] });
    };

    const run = async (send: () => Promise<CommandOutcomeResult<VersionWriteResult>>) => {
        setFormMessage(null);
        try {
            const outcome = await send();
            if (!outcome.sent) return;
            leaving.current = true;
            if (isSettingsChange(outcome.response)) {
                void navigate({ to: "/system-settings/approvals/$changeId", params: { changeId: outcome.response.id } });
            } else {
                backToDetail();
            }
        } catch (error) {
            reportError(error);
        }
    };

    const submit = (values: VersionFormValues) =>
        run(() =>
            write.submit({
                key: paramKey,
                ...(existing ? { versionId: existing.id } : {}),
                body: toVersionRequest(values, valueSchema),
            }),
        );
    const submitForm = form.handleSubmit(submit);
    // An uncertain form resends the stored attempt: the fields are read-only and the stored values stay as they are.
    const onSubmit = (event: FormEvent) => {
        if (!uncertain) return submitForm(event);
        event.preventDefault();
        return run(write.resend);
    };

    const pending = write.isSaving || form.formState.isSubmitting;
    const title = `${existing ? "Koreksi Versi" : "Versi Baru"} — ${paramKey}`;
    const submitLabel = pending ? "Menyimpan..." : uncertain ? "Kirim Ulang" : detail.sensitive ? "Ajukan" : "Simpan";
    const earliest = detail.earliest_effective_from;
    const errorOf = (path: string): FieldError | undefined => {
        let node: unknown = errors;
        for (const part of path.split(".")) node = typeof node === "object" && node !== null ? (node as Record<string, unknown>)[part] : undefined;
        return node as FieldError | undefined;
    };

    return (
        <div className="flex w-full flex-col gap-5">
            <header className="flex flex-col gap-2">
                <Link to="/system-settings/parameters/$key" params={{ key: paramKey }} search={{ section: "versions" }} className="inline-flex w-fit items-center gap-1 text-sm text-muted-foreground hover:text-foreground">
                    <ChevronLeft aria-hidden className="size-4" />
                    {paramKey}
                </Link>
                <h2 className="text-xl font-bold tracking-tight text-foreground">{title}</h2>
            </header>

            {levels.length === 0 ? (
                <Alert variant="warning">
                    <AlertDescription>Parameter ini hanya bisa diubah oleh akun dengan akses semua perusahaan.</AlertDescription>
                </Alert>
            ) : (
                <Form methods={form} noValidate onSubmit={onSubmit} className="flex flex-col gap-5">
                    {uncertain && <UncertainOutcomeNotice onCheck={() => void write.periksaData()} />}
                    {formMessage && (
                        <Alert variant="destructive">
                            <AlertDescription>{formMessage}</AlertDescription>
                        </Alert>
                    )}
                    <fieldset disabled={uncertain} className="flex flex-col gap-5">
                        <section aria-labelledby="scope-heading" className="flex flex-col gap-3 rounded-md border border-border bg-card p-4">
                            <h3 id="scope-heading" className="text-sm font-semibold text-foreground">Cakupan</h3>
                            <VersionScopeFields
                                control={form.control}
                                errors={errors}
                                levels={levels}
                                level={level}
                                current={existing?.scope.id ? { id: existing.scope.id, name: existing.scope.name } : undefined}
                                onLevelChange={() => form.setValue("scope_id", "", { shouldDirty: true })}
                            />
                        </section>
                        <section aria-labelledby="value-heading" className="flex flex-col gap-3 rounded-md border border-border bg-card p-4">
                            <h3 id="value-heading" className="text-sm font-semibold text-foreground">Nilai</h3>
                            <VersionValueFields fields={fields} unit={detail.unit} control={form.control} errorOf={errorOf} />
                        </section>
                        <section aria-labelledby="period-heading" className="flex flex-col gap-3 rounded-md border border-border bg-card p-4">
                            <h3 id="period-heading" className="text-sm font-semibold text-foreground">Periode</h3>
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
                    <VersionImpact paramKey={paramKey} query={impactQuery} unit={detail.unit} />
                    <div className="flex justify-end gap-2">
                        <Button type="button" variant="outline" onClick={requestClose} disabled={pending}>
                            Batal
                        </Button>
                        <Button type="submit" className="font-bold" disabled={pending}>
                            {submitLabel}
                        </Button>
                    </div>
                </Form>
            )}

            <ConfirmDialog
                open={leaveBlocked && !uncertain}
                onOpenChange={(open) => {
                    if (!open && !leaving.current && leaveBlocked) blocker.reset?.();
                }}
                title="Buang perubahan?"
                description="Perubahan yang belum disimpan akan hilang."
                confirmLabel="Buang"
                onConfirm={() => {
                    leaving.current = true;
                    blocker.proceed?.();
                }}
            />
            <CloseUncertainDialog
                open={confirmClose || (leaveBlocked && uncertain)}
                onOpenChange={(open) => {
                    if (open) return;
                    setConfirmClose(false);
                    if (!leaving.current && leaveBlocked) blocker.reset?.();
                }}
                onClose={closeAnyway}
            />
        </div>
    );
}
