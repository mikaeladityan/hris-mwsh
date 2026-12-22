import { useState } from "react";
import { useForm, useFormContext } from "react-hook-form";
import { zodResolver } from "@hookform/resolvers/zod";
import { Link, useNavigate } from "@tanstack/react-router";
import { ChevronLeft } from "lucide-react";
import { usePageTitle } from "@/components/providers/page-title";
import { Alert, AlertDescription } from "@/components/ui/alert";
import { Button } from "@/components/ui/button";
import { Card, CardContent, CardFooter } from "@/components/ui/card";
import { DatePickerForm } from "@/components/ui/form/date-picker";
import { InputForm } from "@/components/ui/form/input";
import { Form } from "@/components/ui/form/main";
import { Skeleton } from "@/components/ui/skeleton";
import { SubmitFlowNotices } from "@/components/ui/submit-flow-notices";
import { useSubmitFlow } from "@/hooks/use-submit-flow";
import type { ResponseSchedulePatternDTO, ScheduleVersionDTO } from "@/lib/contract-types";
import { handleApiFormError } from "@/lib/utils/error";
import { useSchedulePattern } from "../use.schedule";
import { useFormScheduleVersionCreate, useFormScheduleVersionUpdate, useScheduleVersionCreateSlot, type ScheduleVersionCreateSlot } from "../use.schedule-form";
import {
    currentVersion,
    toVersionCreateCommand,
    toVersionUpdateRequest,
    usedShiftCodes,
    versionCreateDefaults,
    VersionCreateSchema,
    versionUpdateDefaults,
    VersionUpdateSchema,
    type VersionCreateValues,
    type VersionUpdateValues,
} from "../version-form.values";
import type { VersionContentValues } from "../pattern-form.values";
import { LeaveGuardDialog, useLeaveGuard } from "./leave-guard";
import { PatternDayRows } from "./pattern-form-days";
import { PatternShiftRows } from "./pattern-form-shifts";

const SAVE_FAILED_MESSAGE = "Versi belum tersimpan. Coba lagi.";
const FORBIDDEN_MESSAGE = "Anda tidak punya izin mengubah pola kerja untuk perusahaan ini.";

interface VersionFormProps {
    patternId: string;
    /** Set for "Ubah Versi" (edit mode); unset for "Tambah Versi" (create mode). */
    versionId?: string;
}

/** The title block and the back link of both modes. */
function Heading({ patternId, title }: { patternId: string; title: string }) {
    return (
        <div className="flex flex-col gap-1">
            <Link to="/schedule/patterns/$id" params={{ id: patternId }} className="inline-flex items-center gap-1 text-xs font-medium text-muted-foreground hover:text-foreground">
                <ChevronLeft aria-hidden className="size-4" /> Detail Pola
            </Link>
            <h1 className="text-2xl font-bold tracking-tight md:text-[28px]">{title}</h1>
        </div>
    );
}

/** The fields that both modes share: the start date, the days or shifts, and the substitute hours. The form comes from the `<Form>` context. */
function VersionFields({ type, usedCodes }: { type: ResponseSchedulePatternDTO["pattern_type"]; usedCodes?: ReadonlySet<string> }) {
    const { control, formState } = useFormContext<VersionContentValues & { valid_from: string }>();
    return (
        <>
            <section className="space-y-4">
                <h2 className="text-sm font-bold text-foreground">Berlaku Mulai</h2>
                <div className="grid gap-4 md:grid-cols-2">
                    <DatePickerForm control={control} name="valid_from" label="Berlaku Mulai" placeholder="Pilih tanggal" required error={formState.errors.valid_from} />
                </div>
            </section>
            <section className="space-y-4">
                <h2 className="text-sm font-bold text-foreground">{type === "SHIFT" ? "Daftar Shift" : "Jadwal per Hari"}</h2>
                {type === "SHIFT" ? <PatternShiftRows usedCodes={usedCodes} /> : <PatternDayRows type={type} />}
            </section>
            {type !== "SHIFT" && (
                <section className="space-y-4">
                    <h2 className="text-sm font-bold text-foreground">Jam Hari Pengganti (opsional)</h2>
                    <div className="grid gap-4 md:grid-cols-2">
                        <InputForm control={control} name="substitute_start" type="time" label="Mulai" error={formState.errors.substitute_start} />
                        <InputForm control={control} name="substitute_end" type="time" label="Selesai" error={formState.errors.substitute_end} />
                    </div>
                </section>
            )}
        </>
    );
}

/** "Tambah Versi" and "Ubah Versi". It waits for the pattern before it mounts the form, so the form starts from the saved values. */
export function VersionForm({ patternId, versionId }: VersionFormProps) {
    usePageTitle(versionId ? "Ubah Versi" : "Tambah Versi");
    const detail = useSchedulePattern(patternId);
    // The attempt lives here: this component stays mounted while the reads below hide the form (FS12).
    const slot = useScheduleVersionCreateSlot();

    if (detail.isLoading) return <Skeleton data-testid="version-form-skeleton" className="h-96 w-full" />;
    if (detail.isError || !detail.data) {
        return (
            <div className="flex flex-col items-center gap-3 py-10 text-center">
                <p className="text-sm font-semibold">Pola kerja gagal dimuat.</p>
                <Button variant="outline" size="sm" onClick={() => void detail.refetch()}>
                    Coba lagi
                </Button>
            </div>
        );
    }
    const pattern = detail.data;
    if (versionId === undefined) return <CreateBody pattern={pattern} slot={slot} />;

    const version = pattern.versions.find((candidate) => candidate.id === versionId);
    if (version === undefined || version.status !== "UPCOMING") {
        return (
            <div className="flex w-full flex-col gap-6">
                <Heading patternId={patternId} title="Ubah Versi" />
                <Alert>
                    <AlertDescription>
                        {version === undefined ? "Versi tidak ditemukan." : "Versi yang sudah berjalan tidak bisa diubah. Tambah versi baru."}
                    </AlertDescription>
                </Alert>
            </div>
        );
    }
    return <EditBody pattern={pattern} version={version} />;
}

function CreateBody({ pattern, slot }: { pattern: ResponseSchedulePatternDTO; slot: ScheduleVersionCreateSlot }) {
    const navigate = useNavigate();
    const write = useFormScheduleVersionCreate(slot, pattern.id);
    const form = useForm<VersionCreateValues>({
        resolver: zodResolver(VersionCreateSchema),
        defaultValues: versionCreateDefaults(currentVersion(pattern.versions), pattern.pattern_type),
    });
    const flow = useSubmitFlow({
        form,
        write,
        toCommand: (values) => ({ id: pattern.id, body: toVersionCreateCommand(values) }),
        onSent: () => {
            guard.leaving.current = true;
            return navigate({ to: "/schedule/patterns/$id", params: { id: pattern.id } });
        },
        failedMessage: SAVE_FAILED_MESSAGE,
        forbiddenMessage: FORBIDDEN_MESSAGE,
        // A rule answer without details (START_BEGUN) shows at the start date.
        unprocessableField: "valid_from",
    });
    const guard = useLeaveGuard({ dirty: form.formState.isDirty, uncertain: flow.uncertain, saving: flow.isSaving });

    return (
        <div className="flex w-full flex-col gap-6">
            <Heading patternId={pattern.id} title={`Tambah Versi: ${pattern.name}`} />
            <Card className="rounded-md border-border shadow-none">
                <Form methods={form} onSubmit={flow.onSubmit} noValidate>
                    <CardContent className="space-y-8 p-4 md:p-6">
                        <SubmitFlowNotices flow={flow} />
                        <fieldset disabled={flow.readOnly} className="contents">
                            <VersionFields type={pattern.pattern_type} />
                        </fieldset>
                    </CardContent>
                    <CardFooter className="flex justify-end gap-2 border-t border-border p-4 md:px-6">
                        <Button asChild type="button" variant="outline">
                            <Link to="/schedule/patterns/$id" params={{ id: pattern.id }}>
                                Batal
                            </Link>
                        </Button>
                        <Button type="submit" disabled={flow.isSaving || flow.lockedByOther}>
                            {flow.submitLabel}
                        </Button>
                    </CardFooter>
                </Form>
            </Card>
            <LeaveGuardDialog guard={guard} uncertain={flow.uncertain} />
        </div>
    );
}

function EditBody({ pattern, version }: { pattern: ResponseSchedulePatternDTO; version: ScheduleVersionDTO }) {
    const navigate = useNavigate();
    const { update } = useFormScheduleVersionUpdate(pattern.id, version.id);
    const [formMessage, setFormMessage] = useState<string | null>(null);
    const form = useForm<VersionUpdateValues>({
        resolver: zodResolver(VersionUpdateSchema),
        defaultValues: versionUpdateDefaults(version, pattern.pattern_type),
    });
    const guard = useLeaveGuard({ dirty: form.formState.isDirty, uncertain: false, saving: update.isPending });

    const submit = form.handleSubmit(async (values) => {
        setFormMessage(null);
        try {
            await update.mutateAsync(toVersionUpdateRequest(values));
            guard.leaving.current = true;
            await navigate({ to: "/schedule/patterns/$id", params: { id: pattern.id } });
        } catch (error) {
            // Issues with a path show on their field, for example SHIFT_IN_USE at its row (AC79). The hook toasts the rest.
            handleApiFormError(error, form.setError, { onUnmappedIssue: setFormMessage });
        }
    });

    return (
        <div className="flex w-full flex-col gap-6">
            <Heading patternId={pattern.id} title={`Ubah Versi ${version.version_no}: ${pattern.name}`} />
            <Card className="rounded-md border-border shadow-none">
                <Form methods={form} onSubmit={submit} noValidate>
                    <CardContent className="space-y-8 p-4 md:p-6">
                        {formMessage !== null && (
                            <Alert variant="destructive">
                                <AlertDescription>{formMessage}</AlertDescription>
                            </Alert>
                        )}
                        <VersionFields type={pattern.pattern_type} usedCodes={usedShiftCodes(version)} />
                    </CardContent>
                    <CardFooter className="flex justify-end gap-2 border-t border-border p-4 md:px-6">
                        <Button asChild type="button" variant="outline">
                            <Link to="/schedule/patterns/$id" params={{ id: pattern.id }}>
                                Batal
                            </Link>
                        </Button>
                        <Button type="submit" disabled={update.isPending}>
                            {update.isPending ? "Menyimpan..." : "Simpan"}
                        </Button>
                    </CardFooter>
                </Form>
            </Card>
            <LeaveGuardDialog guard={guard} uncertain={false} />
        </div>
    );
}
