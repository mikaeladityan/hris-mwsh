// The decisions of the contract type import file route (plan N6). Both rules name one fixed contract path.
import type { FileRouteDeps } from "@/features/me/file-route.server";
import { handleCsvDownload, handleCsvUpload } from "@/lib/import-file-route.server";
import { CSV_IMPORT_BODY_LIMIT_BYTES, CSV_IMPORT_MAX_FILE_BYTES } from "@/lib/import-limits";

/** `POST /api/files/organization-contract-type-import`: the preview of one file. */
export const handleContractTypeImportUpload = (deps: FileRouteDeps, request: Request): Promise<Response> =>
  handleCsvUpload(deps, request, {
    apiPath: "/api/app/organization/contract-types/import/preview",
    bodyLimitBytes: CSV_IMPORT_BODY_LIMIT_BYTES,
    maxFileBytes: CSV_IMPORT_MAX_FILE_BYTES,
  });

/** `GET /api/files/organization-contract-type-import`: the CSV template. */
export const handleContractTypeImportTemplate = (deps: FileRouteDeps, request: Request): Promise<Response> =>
  handleCsvDownload(deps, request, { apiPath: "/api/app/organization/contract-types/import/template" });
