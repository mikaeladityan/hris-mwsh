import { PERMISSIONS, type PermissionKey } from "@/shared/permissions";

/**
 * Whether the reader may correct a record or set an absence on it (attendance BR22): `attendance:correct` is always needed.
 * HR cannot correct the own attendance, and Admin can. Admin is the holder of `attendance:audit:read` (A14), the one key that
 * HR does not have. This only decides which controls show: the API refuses the rest with 403.
 */
export function canChangeRecord(ownRecord: boolean, has: (key: PermissionKey) => boolean): boolean {
  if (!has(PERMISSIONS.attendance.correct)) return false;
  return !ownRecord || has(PERMISSIONS.attendance.auditRead);
}
