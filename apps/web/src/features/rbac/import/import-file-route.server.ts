// The decisions of the rbac import file route (plan N6). The `target` comes from the URL and must be `divisions` or
// `positions` before a rule exists, so the route is no proxy for any other path. The file checks are in the platform.
import { refuse, type FileRouteDeps } from "@/features/me/file-route.server";
import { handleCsvDownload, handleCsvUpload } from "@/lib/import-file-route.server";
import { CSV_IMPORT_BODY_LIMIT_BYTES, CSV_IMPORT_MAX_FILE_BYTES } from "@/lib/import-limits";
import { isRbacImportTarget, RBAC_IMPORT_PATHS } from "./import.rules";

const targetOf = (request: Request) => {
  const target = new URL(request.url).searchParams.get("target");
  return isRbacImportTarget(target) ? target : null;
};

const notFound = () => refuse(404, "Daftar tidak ditemukan", "NOT_FOUND");

/** `POST /api/files/rbac-import?target=<target>`: the preview of one file. */
export async function handleRbacImportUpload(deps: FileRouteDeps, request: Request): Promise<Response> {
  const target = targetOf(request);
  if (!target) return notFound();
  return handleCsvUpload(deps, request, {
    apiPath: RBAC_IMPORT_PATHS[target].preview,
    bodyLimitBytes: CSV_IMPORT_BODY_LIMIT_BYTES,
    maxFileBytes: CSV_IMPORT_MAX_FILE_BYTES,
  });
}

/** `GET /api/files/rbac-import?target=<target>`: the CSV template of one target. */
export async function handleRbacImportTemplate(deps: FileRouteDeps, request: Request): Promise<Response> {
  const target = targetOf(request);
  if (!target) return notFound();
  return handleCsvDownload(deps, request, { apiPath: RBAC_IMPORT_PATHS[target].template });
}
