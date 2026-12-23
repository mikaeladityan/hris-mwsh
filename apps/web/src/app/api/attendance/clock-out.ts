import { createFileRoute } from "@tanstack/react-router";
import { handlePunchUpload } from "@/features/attendance/punch-route.server";
import { fileRouteDeps } from "@/features/me/file-route-deps.server";

// Clock Out with the live photo (ADR 0033 §10, attendance api.md). The decisions live in `handlePunchUpload`; this file only wires the deps.
export const Route = createFileRoute("/api/attendance/clock-out")({
  server: {
    handlers: {
      POST: ({ request }) => handlePunchUpload(fileRouteDeps(), request, "clock-out"),
    },
  },
});
