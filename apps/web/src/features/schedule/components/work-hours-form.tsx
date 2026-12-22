import { useEffect, useRef, useState } from "react";
import { useFieldArray, useForm } from "react-hook-form";
import { Link, useNavigate } from "@tanstack/react-router";
import { ChevronLeft, Plus } from "lucide-react";
import { usePageTitle } from "@/components/providers/page-title";
import { Button } from "@/components/ui/button";
import { Card, CardContent, CardFooter } from "@/components/ui/card";
import { Form } from "@/components/ui/form/main";
import { SelectForm } from "@/components/ui/form/select";
import { Skeleton } from "@/components/ui/skeleton";
import { useLookupCompanies } from "@/features/settings/lookup/use.lookup";
import { useSchedulePatternDefaults, useScheduleStartDate } from "../use.schedule";
import { useActionScheduleWorkHours } from "../use.schedule-work-hours";
import { allCreated, mergeResults, retryRequest, type WorkHoursResult } from "../work-hours.result";
import {
    emptyWorkHoursGroup,
    toWorkHoursRequest,
    WORK_HOURS_MAX_GROUPS,
    workHoursDefaults,
    workHoursResolver,
    type DefaultBreak,
    type WorkHoursValues,
} from "../work-hours.values";
import { LeaveGuardDialog, useLeaveGuard } from "./leave-guard";
import { WorkHoursGroup } from "./work-hours-group";
import { WorkHoursResultView } from "./work-hours-result";

const SUBMIT_LABEL = "Tambah Pola Kerja";
const RETRY_LABEL = "Coba Lagi untuk yang Gagal";

interface BodyProps {
    companies: { id: string; name: string }[];
    defaultBreak: DefaultBreak | undefined;
}

/** True when this group is created in full: its fields stay read only while the others are fixed. */
const groupDone = (result: WorkHoursResult | null, index: number): boolean => {
    const group = result?.groups.find((entry) => entry.group_index === index);
    return group !== undefined && group.pattern.ok && group.targets.every((target) => target.ok);
};

function WorkHoursFormBody({ companies, defaultBreak }: BodyProps) {
    const navigate = useNavigate();
    // One key for this page open: a resend of the same body sends the same derived keys (AC124).
    const formKey = useRef(crypto.randomUUID());
    const known = useRef(new Map<number, string>());
    const [result, setResult] = useState<WorkHoursResult | null>(null);
    const { save } = useActionScheduleWorkHours();

    const onlyCompany = companies.length === 1 ? (companies[0]?.id ?? "") : "";
    const form = useForm<WorkHoursValues>({
        resolver: workHoursResolver(formKey.current),
        defaultValues: workHoursDefaults(onlyCompany, defaultBreak, ""),
    });
    const { control, formState, setValue, getValues, watch } = form;
    const { fields, append, remove } = useFieldArray({ control, name: "groups" });
    const companyId = watch("company_id");
    const startDate = useScheduleStartDate(companyId || undefined).data?.earliest_valid_from;

    // The first start date of each group comes from the lookup of the company (AC125). A date that HR set stays.
    useEffect(() => {
        if (!startDate) return;
        getValues("groups").forEach((group, index) => {
            if (group.valid_from === "") setValue(`groups.${index}.valid_from`, startDate);
        });
    }, [startDate, fields.length, getValues, setValue]);

    const complete = result !== null && allCreated(result);
    const failedExists = result !== null && !complete;
    const guard = useLeaveGuard({ dirty: formState.isDirty && !complete, uncertain: false, saving: save.isPending });

    const submit = form.handleSubmit(async (values) => {
        const request = toWorkHoursRequest(values, formKey.current, known.current);
        const send = result ? retryRequest(request, result) : request;
        const next = await save.mutateAsync(send).catch(() => null);
        if (!next) return;
        next.groups.forEach((group) => {
            if (group.pattern.ok) known.current.set(group.group_index, group.pattern.pattern_id);
        });
        setResult(result ? mergeResults(result, next) : next);
    });

    const cancel = () => {
        if (save.isPending) return;
        void navigate({ to: "/schedule/patterns", search: { page: 1 } });
    };

    const names = watch("groups").map((group) => group.name);

    return (
        <Form methods={form} onSubmit={submit} noValidate>
            <div className="flex w-full flex-col gap-6">
                {result && <WorkHoursResultView result={result} groupNames={names} />}
                <Card className="rounded-md border-border shadow-none">
                    <CardContent className="space-y-4 p-4 md:p-6">
                        {companies.length > 1 && (
                            <div className="max-w-sm">
                                <SelectForm
                                    control={control}
                                    name="company_id"
                                    label="Perusahaan"
                                    placeholder="Pilih perusahaan"
                                    options={companies.map((item) => ({ value: item.id, label: item.name }))}
                                    canSearching
                                    required
                                    error={formState.errors.company_id}
                                />
                            </div>
                        )}
                        <p className="text-sm text-muted-foreground">Atur jam kerja dan istirahat untuk beberapa kelompok sekaligus.</p>
                    </CardContent>
                </Card>

                {fields.map((field, index) => (
                    <WorkHoursGroup
                        key={field.id}
                        index={index}
                        defaultBreak={defaultBreak}
                        done={groupDone(result, index)}
                        canRemove={fields.length > 1}
                        onRemove={() => remove(index)}
                    />
                ))}
                {formState.errors.groups?.root?.message && <p className="text-xs text-destructive">{formState.errors.groups.root.message}</p>}

                {fields.length < WORK_HOURS_MAX_GROUPS && !result && (
                    <div>
                        <Button type="button" variant="outline" size="sm" onClick={() => append(emptyWorkHoursGroup(defaultBreak, startDate ?? ""))}>
                            <Plus aria-hidden className="size-4" /> Tambah Kelompok
                        </Button>
                    </div>
                )}

                <Card className="rounded-md border-border shadow-none">
                    <CardFooter className="flex justify-end gap-2 p-4 md:px-6">
                        {complete ? (
                            <Button asChild>
                                <Link to="/schedule/assignments" search={{ page: 1 }}>
                                    Lihat Penetapan Pola
                                </Link>
                            </Button>
                        ) : (
                            <>
                                <Button type="button" variant="outline" onClick={cancel} disabled={save.isPending}>
                                    Batal
                                </Button>
                                <Button type="submit" disabled={save.isPending}>
                                    {save.isPending ? "Menyimpan..." : failedExists ? RETRY_LABEL : SUBMIT_LABEL}
                                </Button>
                            </>
                        )}
                    </CardFooter>
                </Card>
            </div>
            <LeaveGuardDialog guard={guard} uncertain={false} />
        </Form>
    );
}

/**
 * `/schedule/patterns/new`: the quick form "Atur Jam Kerja" (schedule/ui.md → Atur Jam Kerja; BR57, DS-F03). The page waits
 * for the companies and the Settings defaults, so a new group shows the default break at once (AC125).
 */
export function WorkHoursForm() {
    usePageTitle("Atur Jam Kerja");
    const companies = useLookupCompanies({});
    const settings = useSchedulePatternDefaults();

    const items = companies.data?.pages.flatMap((page) => page.items) ?? [];
    const loading = companies.isLoading || settings.isLoading;
    const defaultBreak: DefaultBreak | undefined = settings.data ? { minutes: settings.data.default_break_minutes, paid: settings.data.default_break_paid } : undefined;

    return (
        <div className="flex w-full flex-col gap-6">
            <div className="flex flex-col gap-1">
                <Link to="/schedule/patterns" search={{ page: 1 }} className="inline-flex items-center gap-1 text-xs font-medium text-muted-foreground hover:text-foreground">
                    <ChevronLeft aria-hidden className="size-4" /> Pola Kerja
                </Link>
                <div className="flex flex-wrap items-center justify-between gap-2">
                    <h1 className="text-2xl font-bold tracking-tight md:text-[28px]">Atur Jam Kerja</h1>
                    <Link to="/schedule/patterns/new" search={{ form: "lanjutan" }} className="text-sm font-medium text-muted-foreground hover:text-foreground">
                        Pengaturan Lanjutan
                    </Link>
                </div>
            </div>
            {loading ? <Skeleton className="h-64 w-full" /> : <WorkHoursFormBody companies={items} defaultBreak={defaultBreak} />}
        </div>
    );
}
