import { createFileRoute } from "@tanstack/react-router";
import { fileRouteDeps } from "@/features/me/file-route-deps.server";
import { handleRbacImportTemplate, handleRbacImportUpload } from "@/features/rbac/import/import-file-route.server";

// The division and position import file route (ADR 0033 §10): the upload and the template. The decisions live in the handlers.
export const Route = createFileRoute("/api/files/rbac-import")({
  server: {
    handlers: {
      POST: ({ request }) => handleRbacImportUpload(fileRouteDeps(), request),
      GET: ({ request }) => handleRbacImportTemplate(fileRouteDeps(), request),
    },
  },
});
