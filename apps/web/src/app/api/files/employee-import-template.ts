import { createFileRoute } from "@tanstack/react-router";
import { importFileRouteDeps } from "@/features/employee/import/import-file-route-deps.server";
import { handleImportTemplate } from "@/features/employee/import/import-file-route.server";

// The template download of the employee import (ADR 0033 §10). The decisions live in `handleImportTemplate`.
export const Route = createFileRoute("/api/files/employee-import-template")({
  server: {
    handlers: {
      GET: ({ request }) => handleImportTemplate(importFileRouteDeps(), request),
    },
  },
});
