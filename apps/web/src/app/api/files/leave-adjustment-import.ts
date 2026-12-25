import { createFileRoute } from "@tanstack/react-router";
import { fileRouteDeps } from "@/features/me/file-route-deps.server";
import { LEAVE_IMPORT_UPLOAD_RULE } from "@/features/leave/leave.import.rules";
import { handleCsvUpload } from "@/lib/import-file-route.server";

// The adjustment upload preview (leave/api.md → adjustment-imports, ADR 0033 §10). The decisions live in `handleCsvUpload`;
// this file only wires the deps and the rule. The file and the text field `reason` are the only parts of the body.
export const Route = createFileRoute("/api/files/leave-adjustment-import")({
  server: {
    handlers: {
      POST: ({ request }) => handleCsvUpload(fileRouteDeps(), request, LEAVE_IMPORT_UPLOAD_RULE),
    },
  },
});
