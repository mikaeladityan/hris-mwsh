import { createFileRoute } from "@tanstack/react-router";
import { fileRouteDeps } from "@/features/me/file-route-deps.server";
import { SOURCE_IMPORT_DOWNLOAD_RULE } from "@/features/calendar/entry-import.rules";
import { handleCsvDownload } from "@/lib/import-file-route.server";

// The source import template (calendar/api.md endpoint 19, C-AC84). The API sends the file; this route streams it.
export const Route = createFileRoute("/api/files/calendar-source-template")({
  server: {
    handlers: {
      GET: ({ request }) => handleCsvDownload(fileRouteDeps(), request, SOURCE_IMPORT_DOWNLOAD_RULE),
    },
  },
});
