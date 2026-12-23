import { createFileRoute } from "@tanstack/react-router";
import { importFileRouteDeps } from "@/features/employee/import/import-file-route-deps.server";
import { handleImportCredentials } from "@/features/employee/import/import-file-route.server";

// The one-time credential download of the employee import (BR55). POST only: the first success deletes the stored file.
export const Route = createFileRoute("/api/files/employee-import-credentials")({
  server: {
    handlers: {
      POST: ({ request }) => handleImportCredentials(importFileRouteDeps(), request),
    },
  },
});
