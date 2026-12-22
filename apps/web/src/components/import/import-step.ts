import type { ImportPreviewDTO, ImportRunStatusDTO } from "@/lib/contract-types";

export type ImportStep = "idle" | "uploading" | "previewing" | "executing" | "done";

export type ImportStepInput = {
  /** The chosen berkas that the module hook is sending or has sent. */
  file?: File | null;
  /** The module hook is sending the berkas. It keeps the Unggah step without a `File` object. */
  isUploading?: boolean;
  /** The preview that the upload returned. */
  preview?: ImportPreviewDTO | null;
  /** The id that execute returned (202). It is set before the first status answer. */
  importId?: string | null;
  /** The latest status of the run. */
  status?: ImportRunStatusDTO | null;
};

/** The step of `ImportSteps` (1 to 4) for each step. `idle` and `uploading` are both the Unggah step. */
export const IMPORT_STEP_NUMBER: Record<ImportStep, 1 | 2 | 3 | 4> = {
  idle: 1,
  uploading: 1,
  previewing: 2,
  executing: 3,
  done: 4,
};

/** The wizard step, derived during render from the server state (FT05). Never copied into a state. */
export function deriveImportStep({ file, isUploading, preview, importId, status }: ImportStepInput): ImportStep {
  if (status && (status.state === "completed" || status.state === "failed")) return "done";
  if (status || importId) return "executing";
  if (preview) return "previewing";
  if (file || isUploading) return "uploading";
  return "idle";
}
