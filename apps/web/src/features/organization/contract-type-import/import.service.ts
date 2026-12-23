import { unwrapBff } from "@/lib/bff-result";
import type {
  ImportEnqueuedDTO,
  RequestOrganizationImportExecuteDTO,
  ResponseOrganizationImportPreviewDTO,
  ResponseOrganizationImportStatusDTO,
} from "@/lib/contract-types";
import { uploadCsv } from "@/lib/import-upload";
import { contractTypeImportExecuteFn, contractTypeImportStatusFn } from "./import.functions";
import { CONTRACT_TYPE_IMPORT_FILE_ROUTE as FILE_ROUTE } from "./import.rules";

// Gate `master-data:manage`.

/** The review of one file. The file goes to the BFF file route, never to the API. */
export const previewImport = (file: File): Promise<ResponseOrganizationImportPreviewDTO> =>
  uploadCsv<ResponseOrganizationImportPreviewDTO>(FILE_ROUTE, file);

/** The href of the template download (a GET of the file route). */
export const templateUrl = (): string => FILE_ROUTE;

// 202: the run is queued. 409 for a second execute of one run; 400 for an expired review.
export const executeImport = async (body: RequestOrganizationImportExecuteDTO): Promise<ImportEnqueuedDTO> =>
  unwrapBff(await contractTypeImportExecuteFn({ data: { body } }));

export const getImportStatus = async (importId: string): Promise<ResponseOrganizationImportStatusDTO> =>
  unwrapBff(await contractTypeImportStatusFn({ data: { params: { import_id: importId } } }));
