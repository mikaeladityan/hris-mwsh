import { unwrapBff } from "@/lib/bff-result";
import type {
  ImportEnqueuedDTO,
  RequestRbacImportExecuteDTO,
  ResponseRbacImportPreviewDTO,
  ResponseRbacImportStatusDTO,
} from "@/lib/contract-types";
import { uploadCsv } from "@/lib/import-upload";
import {
  divisionImportExecuteFn,
  divisionImportStatusFn,
  positionImportExecuteFn,
  positionImportStatusFn,
} from "./import.functions";
import { rbacImportFileUrl, type RbacImportTarget } from "./import.rules";

// Gate `system:division:manage` (divisions) or `system:position:manage` (positions), and `company:access:all` (BR12).

/** The review of one file. The file goes to the BFF file route, never to the API. */
export const previewImport = (target: RbacImportTarget, file: File): Promise<ResponseRbacImportPreviewDTO> =>
  uploadCsv<ResponseRbacImportPreviewDTO>(rbacImportFileUrl(target), file);

/** The href of the template download (a GET of the file route). */
export const templateUrl = (target: RbacImportTarget): string => rbacImportFileUrl(target);

// 202: the run is queued. 409 for a second execute of one run; 400 for an expired review. There is no mode: the import only creates.
export const executeImport = async (
  target: RbacImportTarget,
  body: RequestRbacImportExecuteDTO,
): Promise<ImportEnqueuedDTO> =>
  unwrapBff(
    target === "divisions"
      ? await divisionImportExecuteFn({ data: { body } })
      : await positionImportExecuteFn({ data: { body } }),
  );

export const getImportStatus = async (
  target: RbacImportTarget,
  importId: string,
): Promise<ResponseRbacImportStatusDTO> =>
  unwrapBff(
    target === "divisions"
      ? await divisionImportStatusFn({ data: { params: { import_id: importId } } })
      : await positionImportStatusFn({ data: { params: { import_id: importId } } }),
  );
