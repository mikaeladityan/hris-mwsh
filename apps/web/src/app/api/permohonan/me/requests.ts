import { createFileRoute } from "@tanstack/react-router";
import { fileRouteDeps } from "@/features/me/file-route-deps.server";
import { handlePermohonanCreateUpload } from "@/features/permohonan/permohonan-route.server";

// The own create with files (ADR 0033 §10, permohonan api.md). The decisions live in `handlePermohonanCreateUpload`; this file only wires the deps.
export const Route = createFileRoute("/api/permohonan/me/requests")({
  server: {
    handlers: {
      POST: ({ request }) => handlePermohonanCreateUpload(fileRouteDeps(), request),
    },
  },
});
