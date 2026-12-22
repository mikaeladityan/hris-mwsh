import { useState, type ReactNode } from "react";
import { useForm } from "react-hook-form";
import { zodResolver } from "@hookform/resolvers/zod";
import { Link, useNavigate } from "@tanstack/react-router";
import { ChevronLeft } from "lucide-react";
import { usePageTitle } from "@/components/providers/page-title";
import { Alert, AlertDescription } from "@/components/ui/alert";
import { Button } from "@/components/ui/button";
import { Card, CardContent, CardFooter } from "@/components/ui/card";
import { ConfirmDialog } from "@/components/ui/dialog/dialog.confirm";
import { Form } from "@/components/ui/form/main";
import { InputForm } from "@/components/ui/form/input";
import { MultiSelectForm } from "@/components/ui/form/multi.select";
import { TextareaForm } from "@/components/ui/form/text.area";
import { SubmitFlowNotices } from "@/components/ui/submit-flow-notices";
import { useLookupCompanies, useLookupReferenceItems } from "@/features/settings/lookup/use.lookup";
import { usePanelGuard } from "@/hooks/use-panel-guard";
import { ApiClientError, apiErrorCode } from "@/lib/api-error";
import { classifyMutationOutcome } from "@/lib/mutation-outcome";
import type { ResponsePrivacyNoticeVersionDTO } from "@/lib/contract-types";
import { handleApiFormError } from "@/lib/utils/error";
import {
    RequestPrivacyNoticeVersionCreateSchema,
    toRequestPrivacyNoticeVersionCreate,
    type RequestPrivacyNoticeVersionCreateFormValues,
} from "@hris/shared/privacy-notice/version.schema";
import {
    BODY_LIMIT,
    NOTICE_ACTION_ERRORS,
    permissionLabel,
    SUBMIT_NO_CATEGORY_MESSAGE,
    SUBMIT_UNSAVED_MESSAGE,
} from "../privacy-notice.labels";
import { useFormPrivacyNotice, useFormPrivacyNoticeSubmit, usePrivacyNoticeSubmitSlot } from "../use.privacy-notice";
import { NoticeSubmitDialog } from "./notice-dialogs";

type Flow = NonNullable<ResponsePrivacyNoticeVersionDTO["approval_flow"]>;
type Props = {
    /** The saved draft to edit. Without it, the form creates a new draft. */
    version?: ResponsePrivacyNoticeVersionDTO;
    /** The header menu of the detail page ("Hapus Draf"). */
    headerExtra?: ReactNode;
};

const TARGET = { kind: "privacy-notice-submit" } as const;
const SAVE_FAILED_MESSAGE = "Versi belum tersimpan. Coba lagi.";

/** The step of a 422 `WORKFLOW_STEP_NO_APPROVER` (api.md endpoint 6). The step number may sit at the top of the body or in `details`. */
export function noApproverStep(error: unknown): number | undefined {
    if (!(error instanceof ApiClientError) || apiErrorCode(error) !== "WORKFLOW_STEP_NO_APPROVER") return undefined;
    const body = error.body;
    if (typeof body !== "object" || body === null) return undefined;
    const direct = "step_order" in body ? body.step_order : undefined;
    const nested = "details" in body && typeof body.details === "object" && body.details !== null && "step_order" in body.details ? body.details.step_order : undefined;
    const step = direct ?? nested;
    return typeof step === "number" ? step : undefined;
}

/** The preview of the effective review flow of a draft, with a warning for a step that has no active holder (P-AC6). */
export function NoticeFlowPreview({ flow }: { flow: Flow }) {
    return (
        <section aria-label="Alur Peninjauan" className="space-y-2">
            <h2 className="text-sm font-bold text-foreground">Alur Peninjauan</h2>
            {flow.steps.length === 0 ? (
                <p className="text-sm text-muted-foreground">Belum ada langkah peninjauan.</p>
            ) : (
                <ol className="space-y-1">
                    {flow.steps.map((step) => (
                        <li key={step.step_order} className="text-sm text-foreground">
                            <span className="font-bold">Langkah {step.step_order}</span> · {permissionLabel(step.approver_permission)}
                            {step.time_limit_hours !== null && <span className="text-muted-foreground"> · batas {step.time_limit_hours} jam</span>}
                        </li>
                    ))}
                </ol>
            )}
            {flow.warnings.map((warning) => (
                <Alert key={`${warning.code}-${warning.step_order}`} variant="destructive">
                    <AlertDescription>Langkah {warning.step_order} belum punya penyetuju aktif. Versi tidak bisa diajukan.</AlertDescription>
                </Alert>
            ))}
        </section>
    );
}

const toOptions = (items: Array<{ id: string; name: string }> | undefined) => (items ?? []).map((item) => ({ value: item.id, label: item.name }));

/**
 * `/privacy-notice/new` and the edit mode of a draft (privacy-notice/ui.md; DS-F03, DS-F04): object page with Simpan
 * (secondary on a saved draft) and Ajukan (primary, only on a saved draft). The attempt slot of Ajukan lives here, in the
 * component that stays mounted while the form shows (FS12). A lost answer locks the form until "Kirim Ulang" with the same
 * key (DS-M07). A guard asks "Buang perubahan?" before the page is left with changes (DS-O05).
 */
export function NoticeForm({ version, headerExtra }: Props) {
    usePageTitle(version ? "Ubah Versi Pemberitahuan" : "Versi Baru");
    const navigate = useNavigate();
    const { create, update } = useFormPrivacyNotice();
    const slot = usePrivacyNoticeSubmitSlot<typeof TARGET>();
    const write = useFormPrivacyNoticeSubmit(slot, TARGET);
    const companies = useLookupCompanies({});
    const employeeTypes = useLookupReferenceItems("employee_type", {});
    const categories = useLookupReferenceItems("privacy_change_category", {});
    const [formMessage, setFormMessage] = useState<string | null>(null);
    const [askSubmit, setAskSubmit] = useState(false);

    const form = useForm<RequestPrivacyNoticeVersionCreateFormValues>({
        resolver: zodResolver(RequestPrivacyNoticeVersionCreateSchema),
        defaultValues: {
            title: version?.title ?? "",
            body: version?.body ?? "",
            company_ids: version?.companies.map((item) => item.id) ?? [],
            employee_type_ids: version?.employee_types.map((item) => item.id) ?? [],
            category_ids: version?.categories.map((item) => item.id) ?? [],
        },
    });
    const { control, formState } = form;
    const exit = () => void navigate({ to: "/privacy-notice" });
    const guard = usePanelGuard({ dirty: formState.isDirty, hold: write.uncertain, onClose: exit });
    const readOnly = write.uncertain || write.lockedByOther;
    const saving = create.isPending || update.isPending;

    const onSave = form.handleSubmit(async (values) => {
        setFormMessage(null);
        const body = toRequestPrivacyNoticeVersionCreate(RequestPrivacyNoticeVersionCreateSchema.parse(values));
        try {
            if (version) {
                await update.mutateAsync({ id: version.id, body });
                form.reset(values);
                return;
            }
            const saved = await create.mutateAsync(body);
            guard.allowLeave();
            await navigate({ to: "/privacy-notice/$id", params: { id: saved.id } });
        } catch (error) {
            const code = error instanceof ApiClientError ? apiErrorCode(error) : undefined;
            if (code && NOTICE_ACTION_ERRORS[code]) return setFormMessage(NOTICE_ACTION_ERRORS[code]);
            const unmapped: string[] = [];
            if (handleApiFormError(error, form.setError, { onUnmappedIssue: (message) => unmapped.push(message) })) {
                if (unmapped.length > 0) setFormMessage(unmapped.join(" "));
                return;
            }
            setFormMessage(error instanceof Error && error.message ? error.message : SAVE_FAILED_MESSAGE);
        }
    });

    // Ajukan asks first: the saved text must match the form, and a version needs a category (P-AC9).
    const requestSubmit = () => {
        setFormMessage(null);
        if (formState.isDirty) return setFormMessage(SUBMIT_UNSAVED_MESSAGE);
        if (form.getValues("category_ids").length === 0) {
            form.setError("category_ids", { type: "manual", message: SUBMIT_NO_CATEGORY_MESSAGE });
            return;
        }
        setAskSubmit(true);
    };

    const runSubmit = async () => {
        if (!version) return;
        setFormMessage(null);
        try {
            if (write.uncertain) await write.resend();
            else await write.submit({ id: version.id });
        } catch (error) {
            if (classifyMutationOutcome(error) === "uncertain") return;
            write.settle();
            const step = noApproverStep(error);
            if (step !== undefined) return setFormMessage(`Langkah ${step} belum punya penyetuju aktif. Atur penyetuju lebih dulu, lalu ajukan lagi.`);
            const code = error instanceof ApiClientError ? apiErrorCode(error) : undefined;
            setFormMessage((code && NOTICE_ACTION_ERRORS[code]) || (error instanceof Error && error.message) || SAVE_FAILED_MESSAGE);
        }
    };

    return (
        <div className="flex w-full flex-col gap-6">
            <div className="flex flex-col gap-1">
                <Link to="/privacy-notice" className="inline-flex w-fit items-center gap-1 text-xs font-medium text-muted-foreground hover:text-foreground">
                    <ChevronLeft aria-hidden className="size-4" /> Daftar Pemberitahuan
                </Link>
                <div className="flex flex-wrap items-center justify-between gap-2">
                    <h1 className="text-2xl font-bold tracking-tight md:text-[28px]">{version ? "Ubah Draf Versi" : "Versi Baru"}</h1>
                    {headerExtra}
                </div>
            </div>

            <Card className="rounded-md border-border shadow-none">
                <Form methods={form} onSubmit={onSave} noValidate>
                    <CardContent className="space-y-6 p-4 md:p-6">
                        <SubmitFlowNotices flow={{ uncertain: write.uncertain, lockedByOther: write.lockedByOther, formMessage, periksaData: write.periksaData }} />
                        <fieldset disabled={readOnly} className="contents">
                            <InputForm control={control} name="title" label="Judul" required maxLength={200} error={formState.errors.title} />
                            <TextareaForm control={control} name="body" label="Isi (teks biasa)" required maxLength={BODY_LIMIT} rows={14} error={formState.errors.body} />
                            <div className="grid gap-4 md:grid-cols-3">
                                <MultiSelectForm
                                    control={control}
                                    name="company_ids"
                                    label="Perusahaan *"
                                    placeholder="Pilih perusahaan"
                                    options={toOptions(companies.data?.pages.flatMap((page) => page.items))}
                                    isLoading={companies.isLoading}
                                    error={formState.errors.company_ids}
                                />
                                <MultiSelectForm
                                    control={control}
                                    name="employee_type_ids"
                                    label="Tipe Karyawan (opsional)"
                                    placeholder="Semua tipe"
                                    options={toOptions(employeeTypes.data?.pages.flatMap((page) => page.items))}
                                    isLoading={employeeTypes.isLoading}
                                    error={formState.errors.employee_type_ids as { message?: string } | undefined}
                                />
                                <MultiSelectForm
                                    control={control}
                                    name="category_ids"
                                    label="Kategori Perubahan"
                                    placeholder="Pilih kategori"
                                    options={toOptions(categories.data?.pages.flatMap((page) => page.items))}
                                    isLoading={categories.isLoading}
                                    error={formState.errors.category_ids as { message?: string } | undefined}
                                />
                            </div>
                        </fieldset>
                        {version?.approval_flow && <NoticeFlowPreview flow={version.approval_flow} />}
                    </CardContent>
                    <CardFooter className="flex justify-end gap-2 border-t border-border p-4 md:px-6">
                        <Button type="button" variant="outline" onClick={guard.requestClose}>
                            Batal
                        </Button>
                        {version ? (
                            <>
                                <Button type="submit" variant="outline" disabled={saving || readOnly}>
                                    {saving ? "Menyimpan..." : "Simpan"}
                                </Button>
                                <Button type="button" className="font-bold" disabled={write.isSaving || write.lockedByOther} onClick={write.uncertain ? () => void runSubmit() : requestSubmit}>
                                    {write.isSaving ? "Mengajukan..." : write.uncertain ? "Kirim Ulang" : "Ajukan"}
                                </Button>
                            </>
                        ) : (
                            <Button type="submit" className="font-bold" disabled={saving}>
                                {saving ? "Menyimpan..." : "Simpan"}
                            </Button>
                        )}
                    </CardFooter>
                </Form>
            </Card>

            {version && (
                <NoticeSubmitDialog
                    open={askSubmit}
                    onOpenChange={setAskSubmit}
                    steps={version.approval_flow?.steps ?? []}
                    onConfirm={runSubmit}
                />
            )}
            {[guard.discard, guard.leave].map((state, index) => (
                <ConfirmDialog
                    key={`discard-${index}`}
                    open={state.open}
                    onOpenChange={state.onOpenChange}
                    title="Buang perubahan?"
                    description="Perubahan yang belum disimpan akan hilang."
                    confirmLabel="Buang"
                    onConfirm={state.onConfirm}
                />
            ))}
            {[guard.hold, guard.leaveHold].map((state, index) => (
                <ConfirmDialog
                    key={`hold-${index}`}
                    open={state.open}
                    onOpenChange={state.onOpenChange}
                    title="Tutup tanpa memastikan status?"
                    description="Status pengajuan belum pasti. Pilih Kirim Ulang untuk memastikan sebelum menutup."
                    confirmLabel="Tutup"
                    onConfirm={state.onConfirm}
                />
            ))}
        </div>
    );
}
