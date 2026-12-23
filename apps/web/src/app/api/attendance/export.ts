import { createFileRoute } from "@tanstack/react-router";
import { handleAttendanceExport } from "@/features/attendance/export-route.server";
import { fileRouteDeps } from "@/features/me/file-route-deps.server";

// The CSV data pull (attendance api.md → GET /export, S18). The decisions live in `handleAttendanceExport`; this file only wires the deps.
export const Route = createFileRoute("/api/attendance/export")({
  server: {
    handlers: {
      GET: ({ request }) => handleAttendanceExport(fileRouteDeps(), request),
    },
  },
});
