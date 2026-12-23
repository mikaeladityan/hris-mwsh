import { unwrapBff } from "@/lib/bff-result";
import type {
    ImportEnqueuedDTO,
    ImportRunResultDTO,
    ImportRunStatusDTO,
    ResponseScheduleAssignmentImportConfigDTO,
    ScheduleAssignmentImportPreviewDTO,
    ScheduleAssignmentImportResultDTO,
} from "@/lib/contract-types";
import { uploadCsv } from "@/lib/import-upload";
import { assignmentImportConfigFn, assignmentImportExecuteFn, assignmentImportStatusFn } from "./import.functions";
import { ASSIGNMENT_IMPORT_UPLOAD_PATH } from "./import.rules";

/** `GET /assignments/import/config`: the columns and the limits. The web keeps no copy of them (BR45). */
export const importConfig = async (): Promise<ResponseScheduleAssignmentImportConfigDTO> =>
    unwrapBff(await assignmentImportConfigFn({ data: {} }));

/** `POST /assignments/import/preview`: the file goes to the app route, never to the API. Answers with the preview. */
export const uploadPreview = (file: File): Promise<ScheduleAssignmentImportPreviewDTO> =>
    uploadCsv<ScheduleAssignmentImportPreviewDTO>(ASSIGNMENT_IMPORT_UPLOAD_PATH, file);

/** `POST /assignments/import/execute`: the body holds `import_id` and no mode (BR40). */
export const execute = async (importId: string): Promise<ImportEnqueuedDTO> =>
    unwrapBff(await assignmentImportExecuteFn({ data: { body: { import_id: importId } } }));

/** `GET /assignments/import/status/{import_id}`: a `previewed`, unknown, or foreign run answers 404 (BR43). */
export const status = async (importId: string): Promise<ImportRunStatusDTO> =>
    unwrapBff(await assignmentImportStatusFn({ data: { params: { import_id: importId } } }));

/** The `result` of a finished assignment run. The platform type is narrowed by the `closed` field of the contract result. */
export const assignmentResultOf = (result: ImportRunResultDTO | null | undefined): ScheduleAssignmentImportResultDTO | null =>
    // reason: the status schema carries the platform result; the `closed` field proves the assignment result (contract ScheduleAssignmentImportResult).
    result && "closed" in result ? (result as ScheduleAssignmentImportResultDTO) : null;
