import { createFileRoute } from "@tanstack/react-router";
import { fileRouteDeps } from "@/features/me/file-route-deps.server";
import { ASSIGNMENT_IMPORT_UPLOAD_RULE } from "@/features/schedule/import/import.rules";
import { handleCsvUpload } from "@/lib/import-file-route.server";

// The assignment import upload (schedule/api.md → CSV import, ADR 0033 §10). The decisions live in `handleCsvUpload`;
// this file only wires the deps and the rule. The file is the only part of the body.
export const Route = createFileRoute("/api/files/schedule-assignment-import")({
  server: {
    handlers: {
      POST: ({ request }) => handleCsvUpload(fileRouteDeps(), request, ASSIGNMENT_IMPORT_UPLOAD_RULE),
    },
  },
});
