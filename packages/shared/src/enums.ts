import { z } from "zod";

// Canonical enums — value-matched to apps/api/prisma/schema.prisma. Source of
// truth is Prisma; keep these arrays in sync (SP3 adds a parity check).
export const STATUS = ["PENDING", "ACTIVE", "SUSPENDED"] as const;
export const LogActivities = ["CREATE", "UPDATE", "DELETE", "CLEAN", "LOGIN", "LOGOUT"] as const;
export const NotificationType = ["GENERAL"] as const;
export const REPORT_SCOPE = ["ALL", "SELECTED"] as const;

export const StatusEnumSchema = z.enum(STATUS);
export const LogActivitiesEnumSchema = z.enum(LogActivities);
export const NotificationTypeEnumSchema = z.enum(NotificationType);

export type StatusEnumDTO = z.infer<typeof StatusEnumSchema>;
export type LogActivitiesDTO = z.infer<typeof LogActivitiesEnumSchema>;
export type NotificationTypeDTO = z.infer<typeof NotificationTypeEnumSchema>;
