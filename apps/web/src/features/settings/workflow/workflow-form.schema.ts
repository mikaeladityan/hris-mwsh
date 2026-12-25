// Form schema of the workflow version page. It extends the shared request schema: the company is one select
// whose value is "all" or a company id, and the condition is "always" or a registered condition.
import { z } from "zod";
import {
    RequestSettingsWorkflowStepBaseSchema,
    RequestSettingsWorkflowVersionBaseSchema,
} from "@hris/shared/settings/workflow.schema";
import type { RequestSettingsWorkflowVersionDTO } from "@/lib/contract-types";

/** Select value of "Semua perusahaan" (company_id null on the wire). */
export const ALL_COMPANIES = "all";
/** Select value of an empty condition (condition null on the wire). */
export const ALWAYS = "always";

// The form keeps its own string rules. The kind rule of the shared step schema is added by the step editor (T119).
const StepFormSchema = RequestSettingsWorkflowStepBaseSchema.omit({ approver_kind: true, approver_permission: true, condition: true }).extend({
    approver_permission: z.string().min(1, "Penyetuju wajib dipilih"),
    condition: z.string(),
});

export const WorkflowVersionFormSchema = RequestSettingsWorkflowVersionBaseSchema.omit({
    company_id: true,
    idempotency_key: true,
    steps: true,
}).extend({
    company: z.string().min(1, "Berlaku Untuk wajib dipilih"),
    steps: z
        .array(StepFormSchema, { message: "Langkah harus berupa daftar" })
        .min(1, "Minimal satu langkah")
        .max(10, "Maksimal 10 langkah"),
});

export type WorkflowVersionFormValues = z.input<typeof WorkflowVersionFormSchema>;
export type WorkflowStepFormValues = WorkflowVersionFormValues["steps"][number];

// A blank time limit reaches the schema as null at run time; the schema refuses it with "Batas waktu harus berupa angka".
export const emptyStep = (): WorkflowStepFormValues => ({
    approver_permission: "",
    condition: ALWAYS,
    time_limit_hours: 24,
    escalation_permission: "",
});

/** The form values of a stored wire body: a form that mounts again shows the attempt that waits for its outcome. */
export function fromWorkflowVersionRequest(body: Omit<RequestSettingsWorkflowVersionDTO, "idempotency_key">): WorkflowVersionFormValues {
    return {
        company: body.company_id ?? ALL_COMPANIES,
        effective_from: body.effective_from,
        reason: body.reason,
        steps: body.steps.map((step) => ({
            approver_permission: step.approver_permission ?? "",
            condition: step.condition ?? ALWAYS,
            time_limit_hours: step.time_limit_hours,
            escalation_permission: step.escalation_permission,
        })),
    };
}

/** The wire body of a valid form. The row order is the step order. */
export function toWorkflowVersionRequest(values: z.output<typeof WorkflowVersionFormSchema>): Omit<RequestSettingsWorkflowVersionDTO, "idempotency_key"> {
    return {
        company_id: values.company === ALL_COMPANIES ? null : values.company,
        effective_from: values.effective_from,
        reason: values.reason,
        steps: values.steps.map((step) => ({
            approver_permission: step.approver_permission,
            condition: step.condition === ALWAYS ? null : step.condition,
            time_limit_hours: step.time_limit_hours,
            escalation_permission: step.escalation_permission,
        })),
    };
}
