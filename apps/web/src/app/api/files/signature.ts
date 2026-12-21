import { createFileRoute } from "@tanstack/react-router";
import { fileRouteDeps } from "@/features/me/file-route-deps.server";
import { handleFileUpload } from "@/features/me/file-route.server";

// The signature upload (ADR 0033 §10). The decisions live in `handleFileUpload`; this file only wires the deps.
export const Route = createFileRoute("/api/files/signature")({
  server: {
    handlers: {
      POST: ({ request }) => handleFileUpload(fileRouteDeps(), request, "signature"),
    },
  },
});
