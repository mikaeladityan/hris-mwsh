import { unwrapBff } from "@/lib/bff-result";
import type {
  ImportEnqueuedDTO,
  RequestSettingsImportExecuteDTO,
  ResponseSettingsImportPreviewDTO,
  ResponseSettingsImportStatusDTO,
  SettingsImportListDTO,
} from "@/lib/contract-types";
import { uploadCsv } from "@/lib/import-upload";
import { settingsImportExecuteFn, settingsImportStatusFn } from "./import.functions";
import { settingsImportFileUrl } from "./import.rules";

// Gate `master-data:manage`; the companies routes also need `company:access:all` (BR53).

/** The review of one file. The file goes to the BFF file route, never to the API. */
export const previewImport = (list: SettingsImportListDTO, file: File): Promise<ResponseSettingsImportPreviewDTO> =>
  uploadCsv<ResponseSettingsImportPreviewDTO>(settingsImportFileUrl(list), file);

/** The href of the template download (a GET of the file route). */
export const templateUrl = (list: SettingsImportListDTO): string => settingsImportFileUrl(list);

// 202: the run is queued. 409 for a second execute of one run; 400 for an expired review.
export const executeImport = async (
  list: SettingsImportListDTO,
  body: RequestSettingsImportExecuteDTO,
): Promise<ImportEnqueuedDTO> => unwrapBff(await settingsImportExecuteFn({ data: { params: { list }, body } }));

export const getImportStatus = async (
  list: SettingsImportListDTO,
  importId: string,
): Promise<ResponseSettingsImportStatusDTO> =>
  unwrapBff(await settingsImportStatusFn({ data: { params: { list, import_id: importId } } }));
