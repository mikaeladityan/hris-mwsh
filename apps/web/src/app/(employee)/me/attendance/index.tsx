import { createFileRoute } from "@tanstack/react-router";

// Route shell (T22). Authenticated-only (S01 self-service, the A13 exception): every account punches its own rows.
// No permission guard; the API reads the employee from the token. The page and its loader arrive with T24.
export const Route = createFileRoute("/(employee)/me/attendance/")({});
