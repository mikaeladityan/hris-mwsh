import type { Control, FieldError } from "react-hook-form";
import { TextareaForm } from "@/components/ui/form/text.area";

type Props = {
    control: Control<{ reason: string }>;
    error?: FieldError;
};

/**
 * The field "Alasan" of step 1 (calendar/ui.md → Step 1, BR46). It sits in the `uploadExtra` slot of the platform upload panel and
 * travels with the file as the text of every change request. The wizard checks it before the upload starts.
 */
export function EntryImportReasonField({ control, error }: Props) {
    return <TextareaForm control={control} name="reason" label="Alasan" required maxLength={500} error={error} />;
}
