import { useState } from "react";
import { useForm } from "react-hook-form";
import { zodResolver } from "@hookform/resolvers/zod";
import { useSetAtom } from "jotai";
import { DatePickerForm } from "@/components/ui/form/date-picker";
import { SelectForm } from "@/components/ui/form/select";
import { Sheet, SheetContent } from "@/components/ui/sheet";
import { useLookupLocations } from "@/features/settings/lookup/use.lookup";
import { ApiClientError, apiErrorCode } from "@/lib/api-error";
import { handleApiFormError } from "@/lib/utils/error";
import { errorAtom } from "@/shared/store";
import {
    RequestLocationAssignmentCreateSchema,
    toRequestLocationAssignmentCreate,
    type RequestLocationAssignmentCreateFormValues,
} from "@hris/shared/calendar/location-assignment.schema";
import { ASSIGNMENT_OVERLAP_MESSAGE } from "../calendar.labels";
import { useFormCalendar } from "../use.calendar";
import { PanelFrame } from "./panel-frame";

type Props = {
    open: boolean;
    calendarId: string;
    /** The calendar company: the location list shows only its locations (C-AC20). The API checks it again. */
    companyId: string;
    onClose: () => void;
};

/**
 * Side panel "Tautkan Lokasi" (calendar/ui.md → Location panel; DS-F04): two fields, one primary action "Tambahkan".
 * Open it only for a holder of `calendar:manage`; the API `RequirePerm` stays the authority.
 */
export function LocationPanel({ open, calendarId, companyId, onClose }: Props) {
    return (
        <Sheet open={open} onOpenChange={(next) => !next && onClose()}>
            <SheetContent className="w-full gap-0 p-0 sm:max-w-md">
                {open && <LocationBody calendarId={calendarId} companyId={companyId} onClose={onClose} />}
            </SheetContent>
        </Sheet>
    );
}

function LocationBody({ calendarId, companyId, onClose }: Omit<Props, "open">) {
    const { linkLocation } = useFormCalendar();
    const locations = useLookupLocations({ company_id: companyId });
    const setToast = useSetAtom(errorAtom);
    const [formMessage, setFormMessage] = useState<string | null>(null);
    const form = useForm<RequestLocationAssignmentCreateFormValues>({
        resolver: zodResolver(RequestLocationAssignmentCreateSchema),
        defaultValues: { calendar_id: calendarId, location_id: "", start_date: "" },
    });
    const { control, formState } = form;
    const options = (locations.data?.pages.flatMap((page) => page.items) ?? []).map((item) => ({ value: item.id, label: item.name }));

    const onSubmit = form.handleSubmit(async (values) => {
        setFormMessage(null);
        try {
            await linkLocation.mutateAsync(toRequestLocationAssignmentCreate(RequestLocationAssignmentCreateSchema.parse(values)));
            onClose();
        } catch (error) {
            if (error instanceof ApiClientError && apiErrorCode(error) === "ASSIGNMENT_OVERLAP") return setFormMessage(ASSIGNMENT_OVERLAP_MESSAGE);
            const unmapped: string[] = [];
            if (handleApiFormError(error, form.setError, { onUnmappedIssue: (message) => unmapped.push(message) })) {
                if (unmapped.length > 0) setFormMessage(unmapped.join(" "));
                return;
            }
            setToast({ message: error instanceof Error && error.message ? error.message : "Data gagal disimpan. Coba lagi." });
        }
    });

    return (
        <PanelFrame
            title="Tautkan Lokasi"
            description="Lokasi memakai kalender ini mulai tanggal yang dipilih."
            form={form}
            onSubmit={onSubmit}
            submitLabel="Tambahkan"
            pending={linkLocation.isPending}
            formMessage={formMessage}
            onClose={onClose}
        >
            <SelectForm
                control={control}
                name="location_id"
                label="Lokasi"
                required
                placeholder="Pilih lokasi"
                options={options}
                isLoading={locations.isLoading}
                canSearching
                error={formState.errors.location_id}
            />
            <DatePickerForm control={control} name="start_date" label="Tanggal Mulai" required error={formState.errors.start_date} />
        </PanelFrame>
    );
}
