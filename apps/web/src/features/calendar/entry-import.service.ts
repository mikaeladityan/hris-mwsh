import { unwrapBff } from "@/lib/bff-result";
import type {
    EntryImportPreviewDTO,
    EntryImportResultDTO,
    ImportEnqueuedDTO,
    ImportRunResultDTO,
    ImportRunStatusDTO,
    ResponseCalendarEntryImportConfigDTO,
} from "@/lib/contract-types";
import { uploadCsv } from "@/lib/import-upload";
import { entryImportConfigFn, entryImportExecuteFn, entryImportStatusFn } from "./entry-import.functions";
import { ENTRY_IMPORT_UPLOAD_PATH } from "./entry-import.rules";

/** Endpoint 20: the columns and the limits. The web keeps no copy of them (C-AC83). */
export const importConfig = async (): Promise<ResponseCalendarEntryImportConfigDTO> =>
    unwrapBff(await entryImportConfigFn({ data: {} }));

/** Endpoint 22: the file and the `reason` go to the app route, never to the API. Answers with the preview (201). */
export const uploadPreview = (file: File, reason: string): Promise<EntryImportPreviewDTO> =>
    uploadCsv<EntryImportPreviewDTO>(ENTRY_IMPORT_UPLOAD_PATH, file, { reason });

/** Endpoint 23: the body holds `import_id` and no other field (BR48). */
export const execute = async (importId: string): Promise<ImportEnqueuedDTO> =>
    unwrapBff(await entryImportExecuteFn({ data: { body: { import_id: importId } } }));

/** Endpoint 24: the status of a queued, active, completed, or failed run. A `previewed` run answers 404. */
export const status = async (importId: string): Promise<ImportRunStatusDTO> =>
    unwrapBff(await entryImportStatusFn({ data: { params: { import_id: importId } } }));

/** The `result` of a finished entry run. The platform type is narrowed by the `requests` field of `EntryImportResult`. */
export const entryResultOf = (result: ImportRunResultDTO | null | undefined): EntryImportResultDTO | null =>
    // reason: the status schema carries the platform result; the `requests` field proves the entry result (contract EntryImportResult).
    result && "requests" in result ? (result as EntryImportResultDTO) : null;
