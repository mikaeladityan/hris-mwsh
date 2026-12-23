import { createFileRoute } from "@tanstack/react-router";
import { fileRouteDeps } from "@/features/me/file-route-deps.server";
import { ENTRY_IMPORT_UPLOAD_RULE } from "@/features/calendar/entry-import.rules";
import { handleCsvUpload } from "@/lib/import-file-route.server";

// The entry import upload (calendar/api.md endpoint 22, ADR 0033 §10). The decisions live in `handleCsvUpload`; this file only
// wires the deps and the rule. The `reason` text field travels with the file (README follow-up F2).
export const Route = createFileRoute("/api/files/calendar-import")({
  server: {
    handlers: {
      POST: ({ request }) => handleCsvUpload(fileRouteDeps(), request, ENTRY_IMPORT_UPLOAD_RULE),
    },
  },
});
