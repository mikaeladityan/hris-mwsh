import type { Path, UseFormReturn } from "react-hook-form";
import { ApiClientError } from "@/lib/api-error";
import { handleApiFormError } from "@/lib/utils/error";
import type { AnnouncementFormValues } from "./announcement.schema";

export const AUDIENCE_OUT_OF_SCOPE_MESSAGE = "Ada pilihan audiens di luar cakupan perusahaan Anda";

/** The wire name `display_ends_at` shows on the form field `display_ends_on`. */
const mapPath = (path: string | Array<string | number>): Path<AnnouncementFormValues> | null => {
  const head = Array.isArray(path) ? path[0] : path.split(".")[0];
  if (head === "display_ends_at") return "display_ends_on";
  return null;
};

/**
 * Shows a server error on the form (FF06). A 400 or 422 detail goes to its field; a detail without a field goes to
 * `onFormError`. A 404 means an audience id is out of the company scope (AC12, AC46): the note sits on the audience.
 * Every other error is already a toast from the write hook.
 */
export function showAnnouncementServerError(
  error: unknown,
  form: UseFormReturn<AnnouncementFormValues>,
  onFormError: (message: string) => void,
): void {
  const handled = handleApiFormError<AnnouncementFormValues>(error, form.setError, {
    onUnmappedIssue: onFormError,
    mapPath: (path) => {
      const mapped = mapPath(path);
      if (mapped) return mapped;
      const text = Array.isArray(path) ? path.join(".") : path;
      return text && text.split(".").every(Boolean) ? (text as Path<AnnouncementFormValues>) : null;
    },
  });
  if (!handled && error instanceof ApiClientError && error.status === 404) {
    form.setError("audience_mode", { type: "server", message: AUDIENCE_OUT_OF_SCOPE_MESSAGE });
  }
}
