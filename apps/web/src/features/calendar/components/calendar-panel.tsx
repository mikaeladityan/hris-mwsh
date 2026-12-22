import { useState, type FormEvent, type ReactNode } from "react";
import { useForm, type FieldValues, type UseFormReturn } from "react-hook-form";
import { zodResolver } from "@hookform/resolvers/zod";
import { useSetAtom } from "jotai";
import { Alert, AlertDescription } from "@/components/ui/alert";
import { Button } from "@/components/ui/button";
import { ConfirmDialog } from "@/components/ui/dialog/dialog.confirm";
import { CheckboxForm } from "@/components/ui/form/checkbox";
import { InputForm } from "@/components/ui/form/input";
import { Form } from "@/components/ui/form/main";
import { SelectForm } from "@/components/ui/form/select";
import { Sheet, SheetContent, SheetDescription, SheetFooter, SheetHeader, SheetTitle } from "@/components/ui/sheet";
import { useLookupCompanies } from "@/features/settings/lookup/use.lookup";
import { usePanelGuard } from "@/hooks/use-panel-guard";
import { ApiClientError, apiErrorCode } from "@/lib/api-error";
import type { ResponseCalendarListItemDTO } from "@/lib/contract-types";
import { handleApiFormError } from "@/lib/utils/error";
import { errorAtom } from "@/shared/store";
import {
    RequestCalendarCreateSchema,
    RequestCalendarUpdateBaseSchema,
    RequestCalendarUpdateSchema,
    toRequestCalendarCreate,
    toRequestCalendarUpdate,
    type RequestCalendarCreateFormValues,
    type RequestCalendarUpdateFormValues,
} from "@hris/shared/calendar/calendar.schema";
import { CALENDAR_IN_USE_MESSAGE, DEFAULT_EXISTS_MESSAGE, NAME_TAKEN_MESSAGE } from "../calendar.labels";
import { useFormCalendar } from "../use.calendar";

type Props = {
    open: boolean;
    mode: "create" | "edit";
    /** The row to edit (`mode` edit). */
    calendar?: ResponseCalendarListItemDTO;
    onClose: () => void;
};

/**
 * Side panel "Tambah Kalender" and "Ubah Kalender" (calendar/ui.md → Calendar panel; DS-F04): 4 fields in one group.
 * Open it only for a holder of `calendar:manage`; the API `RequirePerm` stays the authority.
 */
export function CalendarPanel({ open, mode, calendar, onClose }: Props) {
    return (
        <Sheet open={open} onOpenChange={(next) => !next && onClose()}>
            <SheetContent className="w-full gap-0 p-0 sm:max-w-md">
                {open && mode === "create" && <CreateBody onClose={onClose} />}
                {open && mode === "edit" && calendar && <EditBody key={calendar.id} calendar={calendar} onClose={onClose} />}
            </SheetContent>
        </Sheet>
    );
}

interface FrameProps<TValues extends FieldValues> {
    title: string;
    description: string;
    form: UseFormReturn<TValues>;
    onSubmit: (event: FormEvent) => void;
    submitLabel: string;
    pending: boolean;
    /** Edit keeps Simpan off until a field changes. */
    submitDisabled?: boolean;
    formMessage: string | null;
    onClose: () => void;
    children: ReactNode;
}

/** Header, fields area, footer, and the "Buang perubahan?" guard (DS-O05) that both bodies share. */
function PanelFrame<TValues extends FieldValues>({
    title, description, form, onSubmit, submitLabel, pending, submitDisabled = false, formMessage, onClose, children,
}: FrameProps<TValues>) {
    const guard = usePanelGuard({ dirty: form.formState.isDirty, onClose });
    return (
        <>
            <SheetHeader className="border-b border-border p-4 pr-12">
                <SheetTitle className="text-base font-bold text-foreground">{title}</SheetTitle>
                <SheetDescription className="text-xs">{description}</SheetDescription>
            </SheetHeader>
            <Form methods={form} onSubmit={onSubmit} noValidate className="flex min-h-0 flex-1 flex-col">
                <div className="flex flex-1 flex-col gap-4 overflow-y-auto p-4">
                    {formMessage && (
                        <Alert variant="destructive">
                            <AlertDescription>{formMessage}</AlertDescription>
                        </Alert>
                    )}
                    {children}
                </div>
                <SheetFooter className="flex-row justify-end gap-2 border-t border-border p-4">
                    <Button type="button" variant="outline" onClick={guard.requestClose} disabled={pending}>
                        Batal
                    </Button>
                    <Button type="submit" className="font-bold" disabled={pending || submitDisabled}>
                        {pending ? "Menyimpan..." : submitLabel}
                    </Button>
                </SheetFooter>
            </Form>
            {[guard.discard, guard.leave].map((state, index) => (
                <ConfirmDialog
                    key={index}
                    open={state.open}
                    onOpenChange={state.onOpenChange}
                    title="Buang perubahan?"
                    description="Perubahan yang belum disimpan akan hilang."
                    confirmLabel="Buang"
                    onConfirm={state.onConfirm}
                />
            ))}
        </>
    );
}

/** Maps a failed save: the two 409 codes of the form go to their fields; the rest follows FF06. */
function useReportSaveError<TValues extends FieldValues>(form: UseFormReturn<TValues>, setFormMessage: (message: string | null) => void) {
    const setToast = useSetAtom(errorAtom);
    return (error: unknown) => {
        const code = error instanceof ApiClientError ? apiErrorCode(error) : undefined;
        if (code === "NAME_TAKEN") return form.setError("name" as never, { message: NAME_TAKEN_MESSAGE });
        if (code === "DEFAULT_EXISTS") return form.setError("is_default" as never, { message: DEFAULT_EXISTS_MESSAGE });
        if (code === "CALENDAR_IN_USE") return setFormMessage(CALENDAR_IN_USE_MESSAGE);
        const unmapped: string[] = [];
        if (handleApiFormError(error, form.setError, { onUnmappedIssue: (message) => unmapped.push(message) })) {
            if (unmapped.length > 0) setFormMessage(unmapped.join(" "));
            return;
        }
        setToast({ message: error instanceof Error && error.message ? error.message : "Data gagal disimpan. Coba lagi." });
    };
}

function CreateBody({ onClose }: { onClose: () => void }) {
    const { create } = useFormCalendar();
    const companies = useLookupCompanies({});
    const [formMessage, setFormMessage] = useState<string | null>(null);
    const form = useForm<RequestCalendarCreateFormValues>({
        resolver: zodResolver(RequestCalendarCreateSchema),
        defaultValues: { company_id: "", name: "", is_default: false, follows_source: false },
    });
    const { control, formState } = form;
    const report = useReportSaveError(form, setFormMessage);
    const options = (companies.data?.pages.flatMap((page) => page.items) ?? []).map((item) => ({ value: item.id, label: item.name }));

    const onSubmit = form.handleSubmit(async (values) => {
        setFormMessage(null);
        try {
            await create.mutateAsync(toRequestCalendarCreate(RequestCalendarCreateSchema.parse(values)));
            onClose();
        } catch (error) {
            report(error);
        }
    });

    return (
        <PanelFrame
            title="Tambah Kalender"
            description="Satu kalender melayani satu perusahaan."
            form={form}
            onSubmit={onSubmit}
            submitLabel="Tambah"
            pending={create.isPending}
            formMessage={formMessage}
            onClose={onClose}
        >
            <SelectForm
                control={control}
                name="company_id"
                label="Perusahaan"
                required
                placeholder="Pilih perusahaan"
                options={options}
                isLoading={companies.isLoading}
                canSearching
                error={formState.errors.company_id}
            />
            <InputForm control={control} name="name" label="Nama" required maxLength={100} error={formState.errors.name} />
            <CheckboxForm control={control} name="is_default" label="Kalender default" error={formState.errors.is_default} />
            <CheckboxForm control={control} name="follows_source" label="Ikuti sumber hari libur" error={formState.errors.follows_source} />
        </PanelFrame>
    );
}

type EditValues = RequestCalendarUpdateFormValues;
type EditField = keyof EditValues;

function EditBody({ calendar, onClose }: { calendar: ResponseCalendarListItemDTO; onClose: () => void }) {
    const { update } = useFormCalendar();
    const [formMessage, setFormMessage] = useState<string | null>(null);
    const form = useForm<EditValues>({
        resolver: zodResolver(RequestCalendarUpdateBaseSchema),
        defaultValues: { name: calendar.name, is_default: calendar.is_default, follows_source: calendar.follows_source, active: calendar.active },
    });
    const { control, formState } = form;
    const report = useReportSaveError(form, setFormMessage);

    // PATCH carries the changed fields only; `company_id` cannot change.
    const onSubmit = form.handleSubmit(async (values) => {
        setFormMessage(null);
        const changed = Object.fromEntries((Object.keys(formState.dirtyFields) as EditField[]).map((field) => [field, values[field]]));
        try {
            await update.mutateAsync({ id: calendar.id, body: toRequestCalendarUpdate(RequestCalendarUpdateSchema.parse(changed)) });
            onClose();
        } catch (error) {
            report(error);
        }
    });

    return (
        <PanelFrame
            title="Ubah Kalender"
            description={`${calendar.company.name} · ${calendar.name}`}
            form={form}
            onSubmit={onSubmit}
            submitLabel="Simpan"
            pending={update.isPending}
            submitDisabled={!formState.isDirty}
            formMessage={formMessage}
            onClose={onClose}
        >
            <InputForm control={control} name="name" label="Nama" required maxLength={100} error={formState.errors.name} />
            <CheckboxForm control={control} name="is_default" label="Kalender default" error={formState.errors.is_default} />
            <CheckboxForm control={control} name="follows_source" label="Ikuti sumber hari libur" error={formState.errors.follows_source} />
            <CheckboxForm control={control} name="active" label="Aktif" error={formState.errors.active} />
        </PanelFrame>
    );
}
