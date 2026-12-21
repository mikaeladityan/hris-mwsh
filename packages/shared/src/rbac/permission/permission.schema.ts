import { z } from "zod";
import { PERMISSION_KEY_MAX_LENGTH } from "../permissions.js";

// Same values as PermissionLevel in rbac/permission-levels.ts and the catalog level (docs/modules/sso/api.md).
const PermissionLevelSchema = z.enum(["view", "manage", "full"], { message: "Level harus view, manage, atau full" });

export const ResponsePermissionItemSchema = z.object({
  key: z.string({ message: 'Key harus berupa teks' }).max(PERMISSION_KEY_MAX_LENGTH, `Key maksimal ${PERMISSION_KEY_MAX_LENGTH} karakter`),
  description: z.string({ message: 'Deskripsi harus berupa teks' }).max(255, 'Deskripsi maksimal 255 karakter'),
  module: z.string({ message: 'Modul harus berupa teks' }).max(100, 'Modul maksimal 100 karakter'),
  group: z.string({ message: 'Grup harus berupa teks' }).max(100, 'Grup maksimal 100 karakter').optional(),
  // Added 2026-11-20 (sso-multi-app): the editor reads level and dependencies from the item, for static and catalog keys.
  // The API sends both on every item. They stay optional in the schema (H06, additive) until the web fixtures carry them (T14).
  level: PermissionLevelSchema.optional(),
  depends_on: z.array(z.string().max(100)).optional(),
  retired: z.boolean().optional(),
});
export type ResponsePermissionItemDTO = z.infer<typeof ResponsePermissionItemSchema>;
