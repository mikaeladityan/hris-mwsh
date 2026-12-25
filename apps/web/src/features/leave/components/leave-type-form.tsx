import { useState, type ReactNode } from "react";
import { useForm, type UseFormReturn } from "react-hook-form";
import { zodResolver } from "@hookform/resolvers/zod";
import { Link, useNavigate } from "@tanstack/react-router";
import { AlertTriangle, ChevronLeft } from "lucide-react";
import { Can } from "@/components/auth/can";
import { usePageTitle } from "@/components/providers/page-title";
import { TableLoadError } from "@/components/table-load-error";
import { Alert, AlertDescription, AlertTitle } from "@/components/ui/alert";
import { Button } from "@/components/ui/button";
import { Card, CardContent, CardFooter } from "@/components/ui/card";
import { Form } from "@/components/ui/form/main";
import { Skeleton } from "@/components/ui/skeleton";
import { SubmitFlowNotices } from "@/components/ui/submit-flow-notices";
import { usePermissions } from "@/features/auth/use.permissions";
import { LeaveGuardDialog, useLeaveGuard } from "@/features/schedule/components/leave-guard";
import { useSubmitFlow, type SubmitFlow } from "@/hooks/use-submit-flow";
import type { ResponseLeaveTypeDTO } from "@/lib/contract-types";
import { formatNumber } from "@/lib/utils";
import { PERMISSIONS } from "@/shared/permissions";
import {
    LeaveTypeFormSchema,
    leaveTypeFormDefaults,
    leaveTypeToFormValues,
    toLeaveTypeCreateCommand,
    toLeaveTypeUpdateCommand,
    type LeaveTypeFormValues,
} from "../leave-type.values";
import { useFormLeaveTypeCreate, useFormLeaveTypeUpdate, useLeaveType, useLeaveTypeCreateSlot, useLeaveTypeUpdateSlot } from "../use.leave";
import { LeaveTypeFields } from "./leave-type-fields";

const SAVE_FAILED_MESSAGE = "Jenis cuti belum tersimpan. Coba lagi.";
const FORBIDDEN_MESSAGE = "Anda perlu akses semua perusahaan untuk mengubah jenis cuti.";
const LIST_SEARCH = { page: 1 } as const;

type LeaveGuard = ReturnType<typeof useLeaveGuard>;

/** Writing a type needs `master-data:manage` and all-company access: a type is global (leave ui.md → Permission matrix). */
function useCanWriteType() {
    const { hasAll } = usePermissions();
    return hasAll([PERMISSIONS.masterData.manage, PERMISSIONS.company.accessAll]);
}

interface FrameProps {
    title: string;
    form: UseFormReturn<LeaveTypeFormValues>;
    flow: SubmitFlow;
    guard: LeaveGuard;
    /** The save button stays disabled (edit mode, nothing changed). */
    saveDisabled?: boolean;
    codeLocked: boolean;
    children?: ReactNode;
}

/** Object page `/data-master/jenis-cuti/baru` and `/$id` (DS-F03): the breadcrumb, the three groups, and the footer actions. */
function LeaveTypeFrame({ title, form, flow, guard, saveDisabled = false, codeLocked, children }: FrameProps) {
    usePageTitle(title);
    const navigate = useNavigate();
    const canWrite = useCanWriteType();
    const { control, formState } = form;

    const cancel = () => {
        if (flow.isSaving) return;
        void navigate({ to: "/data-master/jenis-cuti", search: LIST_SEARCH });
    };

    return (
        <div className="flex w-full flex-col gap-6">
            <div className="flex flex-col gap-1">
                <Link to="/data-master/jenis-cuti" search={LIST_SEARCH} className="inline-flex items-center gap-1 text-xs font-medium text-muted-foreground hover:text-foreground">
                    <ChevronLeft aria-hidden className="size-4" /> Jenis Cuti/Izin
                </Link>
                <h1 className="text-2xl font-bold tracking-tight md:text-[28px]">{title}</h1>
            </div>
            <Card className="rounded-md border-border shadow-none">
                <Form methods={form} onSubmit={flow.onSubmit} noValidate>
                    <CardContent className="space-y-8 p-4 md:p-6">
                        <SubmitFlowNotices flow={flow} />
                        <fieldset disabled={flow.readOnly || !canWrite} className="contents">
                            <LeaveTypeFields control={control} errors={formState.errors} codeLocked={codeLocked} />
                        </fieldset>
                        {children}
                    </CardContent>
                    <CardFooter className="flex justify-end gap-2 border-t border-border p-4 md:px-6">
                        <Button type="button" variant="outline" onClick={cancel} disabled={flow.isSaving}>
                            {canWrite ? "Batal" : "Kembali"}
                        </Button>
                        {canWrite && (
                            <Button type="submit" disabled={flow.isSaving || flow.lockedByOther || saveDisabled}>
                                {flow.submitLabel}
                            </Button>
                        )}
                    </CardFooter>
                </Form>
            </Card>
            <LeaveGuardDialog guard={guard} uncertain={flow.uncertain} />
        </div>
    );
}

/** `/data-master/jenis-cuti/baru`. One attempt slot lives here; a lost answer locks the form until `Kirim Ulang` (DS-M07). */
export function LeaveTypeCreate() {
    const navigate = useNavigate();
    const write = useFormLeaveTypeCreate(useLeaveTypeCreateSlot());
    const form = useForm<LeaveTypeFormValues>({ resolver: zodResolver(LeaveTypeFormSchema), defaultValues: leaveTypeFormDefaults() });

    const flow = useSubmitFlow({
        form,
        write,
        toCommand: (values) => toLeaveTypeCreateCommand(LeaveTypeFormSchema.parse(values)),
        onSent: () => {
            guard.leaving.current = true;
            return navigate({ to: "/data-master/jenis-cuti", search: LIST_SEARCH });
        },
        failedMessage: SAVE_FAILED_MESSAGE,
        forbiddenMessage: FORBIDDEN_MESSAGE,
        // 409 `TYPE_CODE_TAKEN` shows at the code field.
        conflictField: "code",
    });
    const guard = useLeaveGuard({ dirty: form.formState.isDirty, uncertain: flow.uncertain, saving: flow.isSaving });

    return <LeaveTypeFrame title="Tambah Jenis Cuti" form={form} flow={flow} guard={guard} codeLocked={false} />;
}

/** `/data-master/jenis-cuti/$id`: loads the type, then mounts the edit form with its values. */
export function LeaveTypeEdit({ id }: { id: string }) {
    const detail = useLeaveType(id);
    // The page error shows only while no data exists. A failed reload keeps the form and the edits in it (FU04).
    if (!detail.data) return detail.isError ? <TableLoadError object="jenis cuti" onRetry={() => void detail.refetch()} /> : <Skeleton className="h-96 w-full" />;
    return (
        <div className="flex flex-col gap-4">
            {detail.isError && (
                <Alert variant="destructive">
                    <AlertTriangle aria-hidden="true" />
                    <AlertTitle>Data jenis cuti gagal dimuat ulang.</AlertTitle>
                    <AlertDescription>
                        <Button variant="outline" size="sm" onClick={() => void detail.refetch()}>
                            Coba Lagi
                        </Button>
                    </AlertDescription>
                </Alert>
            )}
            <LeaveTypeEditForm type={detail.data} />
        </div>
    );
}

function LeaveTypeEditForm({ type }: { type: ResponseLeaveTypeDTO }) {
    const navigate = useNavigate();
    const write = useFormLeaveTypeUpdate(useLeaveTypeUpdateSlot(), type.id);
    // The values the form opened with. A reload can bring newer values from another HR user; the PATCH holds only what this
    // user changed against the opened values, so a reload never turns an unedited field into an edit.
    const [initial] = useState(() => leaveTypeToFormValues(type));
    const form = useForm<LeaveTypeFormValues>({ resolver: zodResolver(LeaveTypeFormSchema), defaultValues: initial });

    const flow = useSubmitFlow({
        form,
        write,
        toCommand: (values) => ({ id: type.id, body: toLeaveTypeUpdateCommand(LeaveTypeFormSchema.parse(values), initial) }),
        onSent: () => {
            guard.leaving.current = true;
            return navigate({ to: "/data-master/jenis-cuti", search: LIST_SEARCH });
        },
        failedMessage: SAVE_FAILED_MESSAGE,
        forbiddenMessage: FORBIDDEN_MESSAGE,
    });
    const guard = useLeaveGuard({ dirty: form.formState.isDirty, uncertain: flow.uncertain, saving: flow.isSaving });

    return (
        <LeaveTypeFrame
            title={`Ubah ${type.name}`}
            form={form}
            flow={flow}
            guard={guard}
            codeLocked
            saveDisabled={!form.formState.isDirty && !flow.uncertain}
        >
            <CurrentLimits limits={type.current_limits} />
        </LeaveTypeFrame>
    );
}

/** The numbers in force today. Settings owns them, so the page only shows them (BR11). */
function CurrentLimits({ limits }: { limits: ResponseLeaveTypeDTO["current_limits"] }) {
    const rows: Array<[string, string]> = [
        ["Maksimal Hari per Permohonan", `${formatNumber(limits.max_days_per_request)} hari`],
        ["Batas Pengajuan Mundur", `${formatNumber(limits.backdate_limit_work_days)} hari kerja`],
        ["Lampiran Wajib Mulai Hari ke", formatNumber(limits.attachment_from_day)],
    ];
    return (
        <section className="space-y-4">
            <h2 className="text-sm font-bold text-foreground">Angka Berlaku Saat Ini</h2>
            <dl className="grid gap-4 md:grid-cols-3">
                {rows.map(([label, value]) => (
                    <div key={label} className="flex flex-col gap-1">
                        <dt className="text-[10px] font-extrabold uppercase text-muted-foreground">{label}</dt>
                        <dd className="text-sm font-medium tabular-nums">{value}</dd>
                    </div>
                ))}
            </dl>
            <Can perm={PERMISSIONS.settings.read}>
                <Button asChild variant="link" className="h-auto self-start p-0 text-xs">
                    <Link to="/system-settings/parameters">Atur di Pengaturan</Link>
                </Button>
            </Can>
        </section>
    );
}
