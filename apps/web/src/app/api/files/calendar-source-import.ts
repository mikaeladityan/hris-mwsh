import { createFileRoute } from "@tanstack/react-router";
import { fileRouteDeps } from "@/features/me/file-route-deps.server";
import { SOURCE_IMPORT_UPLOAD_RULE } from "@/features/calendar/entry-import.rules";
import { handleCsvUpload } from "@/lib/import-file-route.server";

// The source CSV upload (calendar/api.md endpoint 25, ADR 0033 §10). The decisions live in `handleCsvUpload`: 64 KiB, the
// file only. It replaces the older text/csv route of endpoint 18 (N20).
export const Route = createFileRoute("/api/files/calendar-source-import")({
  server: {
    handlers: {
      POST: ({ request }) => handleCsvUpload(fileRouteDeps(), request, SOURCE_IMPORT_UPLOAD_RULE),
    },
  },
});
