import { createFileRoute } from "@tanstack/react-router";
import { importFileRouteDeps } from "@/features/employee/import/import-file-route-deps.server";
import { EMPLOYEE_IMPORT_DOWNLOAD_RULE } from "@/features/employee/import/import-file-route.server";
import { handleCsvDownload } from "@/lib/import-file-route.server";

// The template download of the employee import (ADR 0033 §10, BR66). The API sends the file; `handleCsvDownload` streams it.
export const Route = createFileRoute("/api/files/employee-import-template")({
  server: {
    handlers: {
      GET: ({ request }) => handleCsvDownload(importFileRouteDeps(), request, EMPLOYEE_IMPORT_DOWNLOAD_RULE),
    },
  },
});
