// The decisions of the settings import file route (plan N6). The `list` comes from the URL and must be one of the
// importable lists before a rule exists, so the route is no proxy for any other path. The file checks are in the platform.
import { refuse, type FileRouteDeps } from "@/features/me/file-route.server";
import { CSV_IMPORT_BODY_LIMIT_BYTES, CSV_IMPORT_MAX_FILE_BYTES } from "@/lib/import-limits";
import { handleCsvDownload, handleCsvUpload } from "@/lib/import-file-route.server";
import { isImportList } from "./import.rules";

const listOf = (request: Request) => {
  const list = new URL(request.url).searchParams.get("list");
  return isImportList(list) ? list : null;
};

const notFound = () => refuse(404, "Daftar tidak ditemukan", "NOT_FOUND");

/** `POST /api/files/settings-master-data-import?list=<list>`: the preview of one file. */
export async function handleSettingsImportUpload(deps: FileRouteDeps, request: Request): Promise<Response> {
  const list = listOf(request);
  if (!list) return notFound();
  return handleCsvUpload(deps, request, {
    apiPath: "/api/app/settings/master-data/import/{list}/preview",
    bodyLimitBytes: CSV_IMPORT_BODY_LIMIT_BYTES,
    maxFileBytes: CSV_IMPORT_MAX_FILE_BYTES,
    params: { list },
  });
}

/** `GET /api/files/settings-master-data-import?list=<list>`: the CSV template of one list. */
export async function handleSettingsImportTemplate(deps: FileRouteDeps, request: Request): Promise<Response> {
  const list = listOf(request);
  if (!list) return notFound();
  return handleCsvDownload(deps, request, {
    apiPath: "/api/app/settings/master-data/import/{list}/template",
    params: { list },
  });
}
