import { unwrapBff } from "@/lib/bff-result";
import type {
    ImportEnqueuedDTO,
    ImportRunResultDTO,
    ImportRunStatusDTO,
    ResponseCalendarSourceImportConfigDTO,
    SourceImportPreviewDTO,
    SourceImportResultDTO,
} from "@/lib/contract-types";
import { uploadCsv } from "@/lib/import-upload";
import { SOURCE_IMPORT_UPLOAD_PATH } from "./entry-import.rules";
import { sourceImportConfigFn, sourceImportExecuteFn, sourceImportStatusFn } from "./source-import.functions";

/** The columns and the fixed limits (BR30). The web keeps no copy of them (C-AC84). */
export const importConfig = async (): Promise<ResponseCalendarSourceImportConfigDTO> =>
    unwrapBff(await sourceImportConfigFn({ data: {} }));

/** The file goes to the app route, never to the API. The source import has no `reason`. Answers with the preview (201). */
export const uploadPreview = (file: File): Promise<SourceImportPreviewDTO> =>
    uploadCsv<SourceImportPreviewDTO>(SOURCE_IMPORT_UPLOAD_PATH, file);

/** The body holds `import_id` and no other field. 409 `SYNC_RUNNING` and 422 `IMPORT_HAS_ERRORS` are refusals (BR54). */
export const execute = async (importId: string): Promise<ImportEnqueuedDTO> =>
    unwrapBff(await sourceImportExecuteFn({ data: { body: { import_id: importId } } }));

/** A `previewed` run answers 404. */
export const status = async (importId: string): Promise<ImportRunStatusDTO> =>
    unwrapBff(await sourceImportStatusFn({ data: { params: { import_id: importId } } }));

/** The `result` of a finished source run. The status schema carries the platform type; `run_id` proves the source result. */
export const sourceResultOf = (result: ImportRunResultDTO | null | undefined): SourceImportResultDTO | null =>
    // reason: the status schema carries the platform result; the `run_id` field proves SourceImportResult (contract).
    result && "run_id" in result ? (result as SourceImportResultDTO) : null;
