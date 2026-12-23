import { createFileRoute } from "@tanstack/react-router";

// Route shell (T22). Authenticated-only (S01 self-service): own month only. The page arrives with T25.
export const Route = createFileRoute("/(employee)/me/attendance/history")({});
