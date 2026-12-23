import { createFileRoute } from "@tanstack/react-router";
import { importFileRouteDeps } from "@/features/employee/import/import-file-route-deps.server";
import { handleImportUpload } from "@/features/employee/import/import-file-route.server";

// The CSV upload of the employee import (ADR 0033 §10, BR66). The decisions live in `handleCsvUpload`; `handleImportUpload`
// adds the employee rule. The file and the declared fields `company_code` and `work_arrangement` are the only parts of the body.
export const Route = createFileRoute("/api/files/employee-import")({
  server: {
    handlers: {
      POST: ({ request }) => handleImportUpload(importFileRouteDeps(), request),
    },
  },
});
