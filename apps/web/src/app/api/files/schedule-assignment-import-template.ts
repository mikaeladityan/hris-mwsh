import { createFileRoute } from "@tanstack/react-router";
import { fileRouteDeps } from "@/features/me/file-route-deps.server";
import { ASSIGNMENT_IMPORT_DOWNLOAD_RULE } from "@/features/schedule/import/import.rules";
import { handleCsvDownload } from "@/lib/import-file-route.server";

// The assignment import template (schedule/api.md → CSV import, AC86). The API sends the file; this route streams it.
export const Route = createFileRoute("/api/files/schedule-assignment-import-template")({
  server: {
    handlers: {
      GET: ({ request }) => handleCsvDownload(fileRouteDeps(), request, ASSIGNMENT_IMPORT_DOWNLOAD_RULE),
    },
  },
});
