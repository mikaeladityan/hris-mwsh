import { createFileRoute } from "@tanstack/react-router";
import { fileRouteDeps } from "@/features/me/file-route-deps.server";
import {
  handleContractTypeImportTemplate,
  handleContractTypeImportUpload,
} from "@/features/organization/contract-type-import/import-file-route.server";

// The contract type import file route (ADR 0033 §10): the upload and the template. The decisions live in the handlers.
export const Route = createFileRoute("/api/files/organization-contract-type-import")({
  server: {
    handlers: {
      POST: ({ request }) => handleContractTypeImportUpload(fileRouteDeps(), request),
      GET: ({ request }) => handleContractTypeImportTemplate(fileRouteDeps(), request),
    },
  },
});
