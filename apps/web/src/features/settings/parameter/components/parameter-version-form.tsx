import { useEffect, useMemo, useRef, useState } from "react";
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
import { errorAtom, notificationAtom } from "@/shared/store";
import { CloseUncertainDialog, UncertainOutcomeNotice, useUncertainWrite } from "@/features/settings/components/uncertain-outcome";
import { SETTINGS_KEYS } from "@/features/settings/settings-keys";
import { allowedScopeLevels, buildValueFields, emptyValue, valueToForm } from "../parameter-value";
import { isSettingsChange, useFormParameterVersion, useParameterDetail, useParameterVersions } from "../use.parameter";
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
    return <VersionFormBody paramKey={paramKey} detail={detail.data} existing={existing} />;
}

function VersionFormBody({
    paramKey,
    detail,
    existing,
}: {
    paramKey: string;
    detail: ResponseSettingsParameterDetailDTO;
    existing?: ResponseSettingsVersionDTO;
}) {
    const navigate = useNavigate();
    const qc = useQueryClient();
    const setError = useSetAtom(errorAtom);
    const setNotice = useSetAtom(notificationAtom);
    const { has } = usePermissions();
    const { create, update } = useFormParameterVersion();
    const write = useUncertainWrite<VersionFormValues>();
    const [formMessage, setFormMessage] = useState<string | null>(null);
    const [confirmClose, setConfirmClose] = useState(false);
    const leaving = useRef(false);

    const levels = useMemo(() => allowedScopeLevels(detail.scope_levels, has(PERMISSIONS.company.accessAll)), [detail.scope_levels, has]);
    const valueSchema = detail.value_schema;
    const fields = useMemo(() => buildValueFields(valueSchema), [valueSchema]);
    const schema = useMemo(() => createVersionFormSchema(valueSchema), [valueSchema]);

    const form = useForm<VersionFormValues>({
        resolver: zodResolver(schema),
        defaultValues: existing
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

    // DS-O05: ask before in-app navigation or a tab close drops changed data.
    const blocker = useBlocker({
        shouldBlockFn: () => isDirty && !leaving.current,
        enableBeforeUnload: isDirty,
        withResolver: true,
    });

    const backToDetail = () => {
        leaving.current = true;
        void navigate({ to: "/system-settings/parameters/$key", params: { key: paramKey }, search: { section: "versions" } });
    };

    const send = (values: VersionFormValues) => {
        const body = toVersionRequest(values, valueSchema);
        return existing ? update.mutateAsync({ key: paramKey, versionId: existing.id, body }) : create.mutateAsync({ key: paramKey, body });
    };

    const reportError = (error: unknown) => {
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

    const submit = async (values: VersionFormValues) => {
        setFormMessage(null);
        try {
            const outcome = await write.attempt(values, send);
            if (outcome.uncertain) return;
            leaving.current = true;
            if (isSettingsChange(outcome.result)) {
                void navigate({ to: "/system-settings/approvals/$changeId", params: { changeId: outcome.result.id } });
            } else {
                backToDetail();
            }
        } catch (error) {
            reportError(error);
        }
    };

    const checkData = () => {
        invalidateKeys(qc, [SETTINGS_KEYS.parameter]);
        setNotice({ title: "Periksa Data", message: "Data terbaru dimuat. Cek daftar versi sebelum Kirim Ulang." });
    };

    const pending = create.isPending || update.isPending || form.formState.isSubmitting;
    const title = `${existing ? "Koreksi Versi" : "Versi Baru"} — ${paramKey}`;
    const submitLabel = pending ? "Menyimpan..." : write.isUncertain ? "Kirim Ulang" : detail.sensitive ? "Ajukan" : "Simpan";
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
                <Form methods={form} noValidate onSubmit={form.handleSubmit(submit)} className="flex flex-col gap-5">
                    {write.isUncertain && <UncertainOutcomeNotice onCheck={checkData} />}
                    {formMessage && (
                        <Alert variant="destructive">
                            <AlertDescription>{formMessage}</AlertDescription>
                        </Alert>
                    )}
                    <fieldset disabled={write.isUncertain} className="flex flex-col gap-5">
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
                        <Button type="button" variant="outline" onClick={write.isUncertain ? () => setConfirmClose(true) : backToDetail} disabled={pending}>
                            Batal
                        </Button>
                        <Button type="submit" className="font-bold" disabled={pending}>
                            {submitLabel}
                        </Button>
                    </div>
                </Form>
            )}

            <ConfirmDialog
                open={blocker.status === "blocked"}
                onOpenChange={(open) => {
                    if (!open && !leaving.current && blocker.status === "blocked") blocker.reset?.();
                }}
                title="Buang perubahan?"
                description="Perubahan yang belum disimpan akan hilang."
                confirmLabel="Buang"
                onConfirm={() => {
                    leaving.current = true;
                    blocker.proceed?.();
                }}
            />
            <CloseUncertainDialog open={confirmClose} onOpenChange={setConfirmClose} onClose={backToDetail} />
        </div>
    );
}
