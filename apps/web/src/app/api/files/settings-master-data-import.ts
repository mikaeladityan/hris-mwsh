import { createFileRoute } from "@tanstack/react-router";
import { fileRouteDeps } from "@/features/me/file-route-deps.server";
import {
  handleSettingsImportTemplate,
  handleSettingsImportUpload,
} from "@/features/settings/master-data/import/import-file-route.server";

// The Data Master import file route (ADR 0033 §10): the upload and the template. The decisions live in the handlers.
export const Route = createFileRoute("/api/files/settings-master-data-import")({
  server: {
    handlers: {
      POST: ({ request }) => handleSettingsImportUpload(fileRouteDeps(), request),
      GET: ({ request }) => handleSettingsImportTemplate(fileRouteDeps(), request),
    },
  },
});
