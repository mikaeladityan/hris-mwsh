import { createFileRoute } from "@tanstack/react-router";
import { fileRouteDeps } from "@/features/me/file-route-deps.server";
import { ENTRY_IMPORT_DOWNLOAD_RULE } from "@/features/calendar/entry-import.rules";
import { handleCsvDownload } from "@/lib/import-file-route.server";

// The entry import template (calendar/api.md endpoint 19 of the entries pair, C-AC83). The API sends the file; this route streams it.
export const Route = createFileRoute("/api/files/calendar-import-template")({
  server: {
    handlers: {
      GET: ({ request }) => handleCsvDownload(fileRouteDeps(), request, ENTRY_IMPORT_DOWNLOAD_RULE),
    },
  },
});
