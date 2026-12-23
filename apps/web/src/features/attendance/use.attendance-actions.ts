import { useMutation } from "@tanstack/react-query";
import type { ApiClientError } from "@/lib/api-error";
import type { ResponseAttendanceChallengeDTO } from "@/lib/contract-types";
import * as attendanceService from "./attendance.service";

// ── ACTION — employee, own rows ───────────────────────────────────────────────
// The challenge is a plain call: it has no key and writes no row of the employee. Every write with an idempotency key (the
// punch, a break, the HR commands, and the cancels) is a command on the shared outcome layer in `use.attendance-commands.ts`
// (FS10, FS12). The punch screen owns its errors, so this hook never toasts and refreshes nothing.
export function useActionAttendanceChallenge() {
  return useMutation<ResponseAttendanceChallengeDTO, ApiClientError, void>({
    mutationFn: () => attendanceService.createChallenge(),
  });
}
