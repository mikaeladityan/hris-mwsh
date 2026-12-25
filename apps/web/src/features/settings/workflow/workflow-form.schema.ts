// Form schema of the workflow version page. It extends the shared request schema: the company is one select
// whose value is "all" or a company id, and the condition is "always" or a registered condition.
import { z } from "zod";
import {
    RequestSettingsWorkflowStepBaseSchema,
    RequestSettingsWorkflowStepSchema,
    RequestSettingsWorkflowVersionBaseSchema,
} from "@hris/shared/settings/workflow.schema";
import type { RequestSettingsWorkflowVersionDTO } from "@/lib/contract-types";

/** Select value of "Semua perusahaan" (company_id null on the wire). */
export const ALL_COMPANIES = "all";
/** Select value of an empty condition (condition null on the wire). */
export const ALWAYS = "always";

const StepFormShape = RequestSettingsWorkflowStepBaseSchema.omit({ approver_kind: true, approver_permission: true, condition: true }).extend({
    approver_kind: z.enum(["PERMISSION", "ATASAN"], { message: "Jenis penyetuju tidak dikenal" }),
    /** The select value: "" is no key. An ATASAN step sends null whatever this holds. */
    approver_permission: z.string(),
    condition: z.string(),
});

type StepForm = z.infer<typeof StepFormShape>;

/** The step as the wire carries it: an ATASAN step has a null key, so a key left in the row never reaches the wire. */
const wireStepOf = (step: StepForm) => ({
    approver_kind: step.approver_kind,
    approver_permission: step.approver_kind === "ATASAN" ? null : step.approver_permission,
    condition: null,
    time_limit_hours: step.time_limit_hours,
    escalation_permission: step.escalation_permission,
});

// The kind rule and the key limits come from the shared step schema (one source, FF02). The other fields keep the checks
// of the base fields above, so each message shows once.
const StepFormSchema = StepFormShape.superRefine((step, ctx) => {
    const checked = RequestSettingsWorkflowStepSchema.safeParse(wireStepOf(step));
    if (checked.success) return;
    for (const issue of checked.error.issues) {
        if (issue.path[0] === "approver_permission" || issue.path[0] === "approver_kind") ctx.addIssue({ code: "custom", path: issue.path, message: issue.message });
    }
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
    approver_kind: "PERMISSION",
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
            approver_kind: step.approver_kind ?? "PERMISSION",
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
            ...wireStepOf(step),
            condition: step.condition === ALWAYS ? null : step.condition,
        })),
    };
}
