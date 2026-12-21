import { z } from "zod";
import { zDate } from "../lib/boundary.js";
import { ResponseUserSchema } from "./user.schema.js";

// PUT /user/:id/act-as-grant replaces the whole Division set (docs/modules/act-as/api.md).
export const RequestActAsGrantSchema = z.object({
  division_ids: z
    .array(z.guid({ message: "ID divisi tidak valid" }), { message: "Divisi harus berupa daftar" })
    .min(1, "Pilih minimal satu divisi")
    .max(100, "Maksimal 100 divisi")
    .refine((ids) => new Set(ids).size === ids.length, "Divisi tidak boleh duplikat"),
}).strict();
export type RequestActAsGrantDTO = z.input<typeof RequestActAsGrantSchema>;

export const ResponseActAsGrantSchema = z.object({
  account_id: z.guid(),
  division_ids: z.array(z.guid()),
  divisions: z.array(z.object({
    id: z.guid(),
    name: z.string(),
  })),
  granted_by: z.string(),
  created_at: zDate,
});
export type ResponseActAsGrantDTO = z.infer<typeof ResponseActAsGrantSchema>;

// Row of GET /user. `has_act_as_grant` is null unless the caller is a system account.
export const ResponseUserListItemSchema = ResponseUserSchema.extend({
  can_act_as: z.boolean({ message: "can_act_as harus berupa boolean" }),
  has_act_as_grant: z.boolean({ message: "has_act_as_grant harus berupa boolean" }).nullable(),
});
export type ResponseUserListItemDTO = z.infer<typeof ResponseUserListItemSchema>;
