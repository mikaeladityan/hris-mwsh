import { createFileRoute } from "@tanstack/react-router";
import { importFileRouteDeps } from "@/features/employee/import/import-file-route-deps.server";
import { EMPLOYEE_IMPORT_UPLOAD_RULE } from "@/features/employee/import/import-file-route.server";
import { handleCsvUpload } from "@/lib/import-file-route.server";

// The CSV upload of the employee import (ADR 0033 §10, BR66). The decisions live in `handleCsvUpload`; this file only wires
// the deps and the rule. The file and the declared fields `company_code` and `work_arrangement` are the only parts of the body.
export const Route = createFileRoute("/api/files/employee-import")({
  server: {
    handlers: {
      POST: ({ request }) => handleCsvUpload(importFileRouteDeps(), request, EMPLOYEE_IMPORT_UPLOAD_RULE),
    },
  },
});
