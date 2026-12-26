import { createFileRoute } from "@tanstack/react-router";
import { fileRouteDeps } from "@/features/me/file-route-deps.server";
import { handlePermohonanOnBehalfUpload } from "@/features/permohonan/permohonan-route.server";

// The HR create on behalf of an employee, with files (ADR 0033 §10, permohonan api.md). The decisions live in
// `handlePermohonanOnBehalfUpload`; this file only wires the deps. The API checks the permission and the employee scope.
export const Route = createFileRoute("/api/permohonan/requests")({
  server: {
    handlers: {
      POST: ({ request }) => handlePermohonanOnBehalfUpload(fileRouteDeps(), request),
    },
  },
});
