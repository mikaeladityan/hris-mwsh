import { z } from "zod";
import type { ContractSchema } from "../lib/contract.ts";

// PUT /user/:id/act-as-grant replaces the whole Division set (docs/modules/act-as/api.md). Form of the grant dialog.
export const RequestActAsGrantSchema = z.object({
  division_ids: z
    .array(z.guid({ message: "ID divisi tidak valid" }), { message: "Divisi harus berupa daftar" })
    .min(1, "Pilih minimal satu divisi")
    .max(100, "Maksimal 100 divisi")
    .refine((ids) => new Set(ids).size === ids.length, "Divisi tidak boleh duplikat"),
}).strict();
export type RequestActAsGrantFormValues = z.input<typeof RequestActAsGrantSchema>;

/** Form value → the generated request. A contract change that the form cannot build fails type check here. */
export const toRequestActAsGrant = (values: z.output<typeof RequestActAsGrantSchema>) =>
  ({ division_ids: values.division_ids }) satisfies ContractSchema<"RequestActAsGrant">;
