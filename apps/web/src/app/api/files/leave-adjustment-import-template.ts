import { createFileRoute } from "@tanstack/react-router";
import { fileRouteDeps } from "@/features/me/file-route-deps.server";
import { LEAVE_IMPORT_DOWNLOAD_RULE } from "@/features/leave/leave.import.rules";
import { handleCsvDownload } from "@/lib/import-file-route.server";

// The adjustment upload template (leave/api.md → adjustment-imports). The API sends the file; this route streams it.
export const Route = createFileRoute("/api/files/leave-adjustment-import-template")({
  server: {
    handlers: {
      GET: ({ request }) => handleCsvDownload(fileRouteDeps(), request, LEAVE_IMPORT_DOWNLOAD_RULE),
    },
  },
});
