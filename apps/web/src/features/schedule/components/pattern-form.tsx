import { useRef } from "react";
import { useForm } from "react-hook-form";
import { zodResolver } from "@hookform/resolvers/zod";
import { Link, useBlocker, useNavigate } from "@tanstack/react-router";
import { ChevronLeft } from "lucide-react";
import { usePageTitle } from "@/components/providers/page-title";
import { Button } from "@/components/ui/button";
import { Card, CardContent, CardFooter } from "@/components/ui/card";
import { ConfirmDialog } from "@/components/ui/dialog/dialog.confirm";
import { DatePickerForm } from "@/components/ui/form/date-picker";
import { Form } from "@/components/ui/form/main";
import { InputForm } from "@/components/ui/form/input";
import { SelectForm, type Option } from "@/components/ui/form/select";
import { SubmitFlowNotices } from "@/components/ui/submit-flow-notices";
import { useLookupCompanies } from "@/features/settings/lookup/use.lookup";
import { useSubmitFlow } from "@/hooks/use-submit-flow";
import { PATTERN_TYPE_LABELS } from "../schedule.labels";
import { patternFormDefaults, PatternFormSchema, shiftsForType, toPatternCreateCommand, type PatternFormValues } from "../pattern-form.values";
import { useFormSchedulePatternCreate, useSchedulePatternCreateSlot } from "../use.schedule-form";
import { PatternDayRows } from "./pattern-form-days";
import { PatternShiftRows } from "./pattern-form-shifts";

const SAVE_FAILED_MESSAGE = "Pola kerja belum tersimpan. Coba lagi.";
const FORBIDDEN_MESSAGE = "Anda tidak punya izin membuat pola kerja untuk perusahaan ini.";
const TYPE_OPTIONS: Option[] = Object.entries(PATTERN_TYPE_LABELS).map(([value, label]) => ({ value, label }));

/**
 * `/schedule/patterns/new`: object page, create mode (schedule/ui.md → Tambah Pola; DS-F03). One attempt slot lives in this
 * component, which stays mounted while the form shows. A lost answer locks the form until "Kirim Ulang" (DS-M07).
 * Changed data asks "Buang perubahan?" before an in-app leave or a tab close (DS-O05).
 */
export function PatternForm() {
    usePageTitle("Tambah Pola Kerja");
    const navigate = useNavigate();
    const slot = useSchedulePatternCreateSlot();
    const write = useFormSchedulePatternCreate(slot);
    const companies = useLookupCompanies({});
    const leaving = useRef(false);

    const form = useForm<PatternFormValues>({ resolver: zodResolver(PatternFormSchema), defaultValues: patternFormDefaults() });
    const { control, formState, setValue, watch } = form;
    const type = watch("pattern_type");

    const flow = useSubmitFlow({
        form,
        write,
        toCommand: toPatternCreateCommand,
        onSent: (response) => {
            leaving.current = true;
            // The detail route comes with T31; a path typed `string` passes the typed `to` until then (L400).
            const to: string = `/schedule/patterns/${response.id}`;
            return navigate({ to });
        },
        failedMessage: SAVE_FAILED_MESSAGE,
        forbiddenMessage: FORBIDDEN_MESSAGE,
    });

    // DS-O05: ask before an in-app leave or a tab close drops changed data. An uncertain outcome (DS-M07) or a running send asks too.
    const blocker = useBlocker({
        shouldBlockFn: () => (formState.isDirty || flow.uncertain || flow.isSaving) && !leaving.current,
        enableBeforeUnload: formState.isDirty || flow.uncertain,
        withResolver: true,
    });
    const leaveBlocked = blocker.status === "blocked";

    const cancel = () => {
        if (flow.isSaving) return;
        void navigate({ to: "/schedule/patterns", search: { page: 1 } });
    };

    return (
        <div className="flex w-full flex-col gap-6">
            <div className="flex flex-col gap-1">
                <Link to="/schedule/patterns" search={{ page: 1 }} className="inline-flex items-center gap-1 text-xs font-medium text-muted-foreground hover:text-foreground">
                    <ChevronLeft aria-hidden className="size-4" /> Pola Kerja
                </Link>
                <h1 className="text-2xl font-bold tracking-tight md:text-[28px]">Tambah Pola Kerja</h1>
            </div>

            <Card className="rounded-md border-border shadow-none">
                <Form methods={form} onSubmit={flow.onSubmit} noValidate>
                    <CardContent className="space-y-8 p-4 md:p-6">
                        <SubmitFlowNotices flow={flow} />
                        <fieldset disabled={flow.readOnly} className="contents">
                            <section className="space-y-4">
                                <h2 className="text-sm font-bold text-foreground">Data Pola</h2>
                                <div className="grid gap-4 md:grid-cols-2">
                                    <InputForm control={control} name="name" label="Nama" required maxLength={100} error={formState.errors.name} />
                                    <SelectForm
                                        control={control}
                                        name="company_id"
                                        label="Perusahaan"
                                        placeholder="Pilih perusahaan"
                                        options={(companies.data?.pages.flatMap((page) => page.items) ?? []).map((item) => ({ value: item.id, label: item.name }))}
                                        isLoading={companies.isLoading}
                                        canSearching
                                        required
                                        error={formState.errors.company_id}
                                    />
                                    <SelectForm
                                        control={control}
                                        name="pattern_type"
                                        label="Tipe"
                                        options={TYPE_OPTIONS}
                                        required
                                        error={formState.errors.pattern_type}
                                        onValueChange={(value) => setValue("shifts", shiftsForType(value as PatternFormValues["pattern_type"], form.getValues("shifts")))}
                                    />
                                    <DatePickerForm control={control} name="valid_from" label="Berlaku Mulai" placeholder="Pilih tanggal" required error={formState.errors.valid_from} />
                                </div>
                            </section>

                            <section className="space-y-4">
                                <h2 className="text-sm font-bold text-foreground">{type === "SHIFT" ? "Daftar Shift" : "Jadwal per Hari"}</h2>
                                {type === "SHIFT" ? <PatternShiftRows form={form} /> : <PatternDayRows form={form} type={type} />}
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
                        </fieldset>
                    </CardContent>
                    <CardFooter className="flex justify-end gap-2 border-t border-border p-4 md:px-6">
                        <Button type="button" variant="outline" onClick={cancel} disabled={flow.isSaving}>
                            Batal
                        </Button>
                        <Button type="submit" disabled={flow.isSaving || flow.lockedByOther}>
                            {flow.submitLabel}
                        </Button>
                    </CardFooter>
                </Form>
            </Card>

            <ConfirmDialog
                open={leaveBlocked}
                onOpenChange={(open) => {
                    if (!open && !leaving.current && leaveBlocked) blocker.reset?.();
                }}
                title="Buang perubahan?"
                description={flow.uncertain ? "Hasil simpan belum pasti. Jika Anda pergi, periksa daftar pola sebelum membuat ulang." : "Perubahan yang belum disimpan akan hilang."}
                confirmLabel="Buang"
                variant="destructive"
                onConfirm={() => {
                    leaving.current = true;
                    blocker.proceed?.();
                }}
            />
        </div>
    );
}
