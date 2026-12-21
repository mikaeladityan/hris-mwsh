import { ApiClientError } from "@/lib/api-error";

const POLL_INTERVAL_MS = 1000;

// Polls while an import job is queued or running. Stops at completed and failed (FD10 gate: skipToken, not enabled).
// Stops on 401, 403, and 429 (FS08). A 5xx keeps polling, because a transient error can recover.
export function importStatusPollInterval<T extends { state: string }>(state: {
  data?: T;
  error: unknown;
}): number | false {
  const jobState = state.data?.state;
  if (jobState === "completed" || jobState === "failed") return false;
  if (state.error instanceof ApiClientError && [401, 403, 429].includes(state.error.status)) return false;
  return POLL_INTERVAL_MS;
}
