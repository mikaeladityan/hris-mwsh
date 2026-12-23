import { useFieldArray, useForm, useWatch } from "react-hook-form";
import { Link, useNavigate } from "@tanstack/react-router";
import { ChevronLeft } from "lucide-react";
import { usePageTitle } from "@/components/providers/page-title";
import { Button } from "@/components/ui/button";
import { Card, CardContent, CardFooter } from "@/components/ui/card";
import { ConfirmDialog } from "@/components/ui/dialog/dialog.confirm";
import { Form } from "@/components/ui/form/main";
import { SelectForm, type Option } from "@/components/ui/form/select";
import { TextareaForm } from "@/components/ui/form/text.area";
import { SubmitFlowNotices } from "@/components/ui/submit-flow-notices";
import { useLookupReferenceItems } from "@/features/settings/lookup/use.lookup";
import { usePanelGuard } from "@/hooks/use-panel-guard";
import { useSubmitFlow } from "@/hooks/use-submit-flow";
import { MAX_CHANGE_ITEMS } from "@hris/shared/calendar/change.schema";
import { changeFormResolver, toChangeCommand, type ChangeFormValues, type ChangeItemValues } from "../calendar-change-form";
import { useCalendarChangeSlot, useCalendarDetail, useCalendarEntries, useCalendarList, useFormCalendarChange } from "../use.calendar";
import { ApprovalFlow } from "./approval-flow";
import { ChangeItemRow } from "./change-item-row";
import { EntryImportMenu } from "./entry-import-menu";

type Props = {
    /** The calendar of the detail page that opened the form. */
    calendarId?: string;
    /** The day that the row menu of the day table selected. */
    entryId?: string;
};

const SAVE_FAILED_MESSAGE = "Permintaan belum tersimpan. Coba lagi.";
const FORBIDDEN_MESSAGE = "Anda tidak punya izin mengajukan perubahan untuk kalender ini.";
const TARGET = { kind: "calendar-change-create" } as const;

const toOptions = (items: Array<{ id: string; name: string }> | undefined): Option[] => (items ?? []).map((item) => ({ value: item.id, label: item.name }));
const initialItem = (entryId: string | undefined): ChangeItemValues => (entryId ? { action: "CHANGE", entry_id: entryId } : { action: "ADD" });

/**
 * `/calendar/changes/new`: object page, create mode, with line items (calendar/ui.md; DS-F03, DS-F04). One attempt slot
 * lives in this component, which stays mounted while the form shows. A lost answer locks the form until "Kirim Ulang"
 * with the same key (DS-M07, FS12). A page guard asks "Buang perubahan?" before the page is left with changes (DS-O05).
 */
export function ChangeForm({ calendarId, entryId }: Props) {
    usePageTitle("Ajukan Perubahan Kalender");
    const navigate = useNavigate();
    const slot = useCalendarChangeSlot<typeof TARGET>();
    const write = useFormCalendarChange(slot, TARGET);
    const calendars = useCalendarList({ page: 1, take: 100, active: true });
    const dayTypes = useLookupReferenceItems("day_type", {});
    const employeeTypes = useLookupReferenceItems("employee_type", {});

    const form = useForm<ChangeFormValues>({
        resolver: changeFormResolver,
        defaultValues: { calendar_id: calendarId ?? "", reason: "", items: [initialItem(entryId)] },
    });
    const { control, formState, setValue } = form;
    const { fields, append, remove } = useFieldArray({ control, name: "items" });
    const chosenCalendar = useWatch({ control, name: "calendar_id" });

    const detail = useCalendarDetail(chosenCalendar);
    // Live days of this year and the next: the targets of Pindah, Ubah, and Hapus.
    const year = new Date().getFullYear();
    const entries = useCalendarEntries(chosenCalendar, { from: `${year}-01-01`, to: `${year + 1}-12-31`, include_cancelled: false });

    const exit = () => {
        if (chosenCalendar) void navigate({ to: "/calendar/$id", params: { id: chosenCalendar } });
        else void navigate({ to: "/calendar" });
    };

    const flow = useSubmitFlow({
        form,
        write,
        toCommand: toChangeCommand,
        onSent: (response) => {
            guard.allowLeave();
            return navigate({ to: "/calendar/changes/$id", params: { id: response.id } });
        },
        failedMessage: SAVE_FAILED_MESSAGE,
        forbiddenMessage: FORBIDDEN_MESSAGE,
    });
    const guard = usePanelGuard({ dirty: formState.isDirty, hold: flow.uncertain, onClose: exit });

    const itemsError = formState.errors.items?.root?.message ?? formState.errors.items?.message;
    const atLimit = fields.length >= MAX_CHANGE_ITEMS;
    const submitLabel = flow.isSaving ? "Menyimpan..." : flow.uncertain ? "Kirim Ulang" : "Ajukan";

    // Another calendar has other days, so a chosen target no longer applies.
    const changeCalendar = () => fields.forEach((_, index) => setValue(`items.${index}.entry_id`, undefined, { shouldDirty: true }));

    return (
        <div className="flex w-full flex-col gap-6">
            <div className="flex items-end justify-between gap-2">
                <div className="flex flex-col gap-1">
                    <Link to="/calendar" className="inline-flex w-fit items-center gap-1 text-xs font-medium text-muted-foreground hover:text-foreground">
                        <ChevronLeft aria-hidden className="size-4" /> Daftar Kalender
                    </Link>
                    <h1 className="text-2xl font-bold tracking-tight md:text-[28px]">Ajukan Perubahan Kalender</h1>
                </div>
                <EntryImportMenu />
            </div>

            <Card className="rounded-md border-border shadow-none">
                <Form methods={form} onSubmit={flow.onSubmit} noValidate>
                    <CardContent className="space-y-6 p-4 md:p-6">
                        <SubmitFlowNotices flow={flow} />
                        <fieldset disabled={flow.readOnly} className="contents">
                            <div className="grid gap-4 md:grid-cols-2">
                                <SelectForm
                                    control={control}
                                    name="calendar_id"
                                    label="Kalender"
                                    required
                                    placeholder="Pilih kalender"
                                    options={calendars.items.map((item) => ({ value: item.id, label: `${item.name} · ${item.company.name}` }))}
                                    isLoading={calendars.isLoading}
                                    canSearching
                                    onValueChange={changeCalendar}
                                    error={formState.errors.calendar_id}
                                />
                                <TextareaForm control={control} name="reason" label="Alasan" required maxLength={500} error={formState.errors.reason} />
                            </div>

                            {detail.data && <ApprovalFlow flow={detail.data.approval_flow} />}

                            <section aria-label="Baris Perubahan" className="space-y-3">
                                <h2 className="text-sm font-bold text-foreground">Baris Perubahan</h2>
                                <ul className="space-y-3">
                                    {fields.map((field, index) => (
                                        <ChangeItemRow
                                            key={field.id}
                                            index={index}
                                            form={form}
                                            entries={entries.data?.items ?? []}
                                            dayTypeOptions={toOptions(dayTypes.data?.pages.flatMap((page) => page.items))}
                                            employeeTypeOptions={toOptions(employeeTypes.data?.pages.flatMap((page) => page.items))}
                                            errors={formState.errors.items}
                                            canRemove={fields.length > 1}
                                            onRemove={() => remove(index)}
                                        />
                                    ))}
                                </ul>
                                {itemsError && <p className="text-xs text-destructive">{itemsError}</p>}
                                <div className="flex items-center gap-3">
                                    <Button type="button" variant="outline" onClick={() => append({ action: "ADD" })} disabled={atLimit}>
                                        Tambah Baris
                                    </Button>
                                    {atLimit && <span className="text-xs text-muted-foreground">Maksimal {MAX_CHANGE_ITEMS} baris per permintaan.</span>}
                                </div>
                            </section>
                        </fieldset>
                    </CardContent>
                    <CardFooter className="flex justify-end gap-2 border-t border-border p-4 md:px-6">
                        <Button type="button" variant="outline" onClick={guard.requestClose}>
                            Batal
                        </Button>
                        <Button type="submit" className="font-bold" disabled={flow.isSaving || flow.lockedByOther}>
                            {submitLabel}
                        </Button>
                    </CardFooter>
                </Form>
            </Card>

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
                    description="Status penyimpanan belum pasti. Pilih Kirim Ulang untuk memastikan sebelum menutup."
                    confirmLabel="Tutup"
                    onConfirm={state.onConfirm}
                />
            ))}
        </div>
    );
}
