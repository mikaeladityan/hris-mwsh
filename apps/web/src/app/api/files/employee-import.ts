import { createFileRoute } from "@tanstack/react-router";
import { importFileRouteDeps } from "@/features/employee/import/import-file-route-deps.server";
import { handleImportUpload } from "@/features/employee/import/import-file-route.server";

// The CSV upload of the employee import (ADR 0033 §10). The decisions live in `handleImportUpload`; this file only wires the deps.
export const Route = createFileRoute("/api/files/employee-import")({
  server: {
    handlers: {
      POST: ({ request }) => handleImportUpload(importFileRouteDeps(), request),
    },
  },
});
