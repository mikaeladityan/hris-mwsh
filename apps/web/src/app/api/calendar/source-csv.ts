import { createFileRoute } from "@tanstack/react-router";
import { handleSourceCsvUpload } from "@/features/calendar/source-csv-route.server";
import { fileRouteDeps } from "@/features/me/file-route-deps.server";

// The holiday CSV upload (calendar/api.md endpoint 18). The decisions live in `handleSourceCsvUpload`; this file wires the deps.
export const Route = createFileRoute("/api/calendar/source-csv")({
  server: {
    handlers: {
      POST: ({ request }) => handleSourceCsvUpload(fileRouteDeps(), request),
    },
  },
});
