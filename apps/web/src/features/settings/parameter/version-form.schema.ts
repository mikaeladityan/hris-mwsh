// Form schema of the parameter version page (create and correct). It extends the shared request schema:
// the number of the value is text in the form and a number on the wire, and the target is "" for Global.
import { z } from "zod";
import { RequestSettingsVersionBaseSchema } from "@hris/shared/settings/version.schema";
import type { RequestSettingsVersionDTO } from "@/lib/contract-types";
import { validateValue, valueFromForm } from "./parameter-value";

type JsonSchema = Record<string, unknown>;

const shape = RequestSettingsVersionBaseSchema.shape;

/** The form schema for the JSON Schema of one catalog entry. The server stays the authority (BR3). */
export function createVersionFormSchema(valueSchema: JsonSchema) {
    return z
        .object({
            scope_level: shape.scope_level,
            scope_id: z.string(),
            value: z.unknown(),
            effective_from: shape.effective_from,
            reason: shape.reason,
        })
        .superRefine((form, ctx) => {
            if (form.scope_level === "global" && form.scope_id !== "") {
                ctx.addIssue({ code: "custom", path: ["scope_id"], message: "Level Global tidak memakai target" });
            }
            if (form.scope_level !== "global" && form.scope_id === "") {
                ctx.addIssue({ code: "custom", path: ["scope_id"], message: "Pilih target" });
            }
            for (const issue of validateValue(valueSchema, form.value)) {
                ctx.addIssue({ code: "custom", path: issue.path, message: issue.message });
            }
        });
}

export type VersionFormValues = z.input<ReturnType<typeof createVersionFormSchema>>;

type VersionBody = Omit<RequestSettingsVersionDTO, "idempotency_key">;

/** Form value → the request body; the hook adds the `idempotency_key` (FS10). */
export function toVersionRequest(values: VersionFormValues, valueSchema: JsonSchema): VersionBody {
    return {
        scope_level: values.scope_level,
        scope_id: values.scope_id === "" ? null : values.scope_id,
        value: valueFromForm(valueSchema, values.value),
        effective_from: values.effective_from,
        reason: values.reason,
    };
}
