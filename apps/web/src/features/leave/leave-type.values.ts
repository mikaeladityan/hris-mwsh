// The form of the leave type page (leave ui.md → Leave types, Forms; BR11, BR12). The order is text in the form and a number on
// the wire. The gender is `ALL` or `FEMALE` in the form: `ALL` is a missing key on create and `null` on update. No `z.coerce` (FF04).
import {
    LeaveCountBasisSchema,
    LeaveDeductsSchema,
    LeaveDocumentRuleSchema,
    LeaveTypeCodeSchema,
    LeaveTypeNameSchema,
    LeaveTypeSortOrderSchema,
} from "@hris/shared/leave/common.schema";
import { z } from "zod";
import type { LeaveTypeDTO } from "@/lib/contract-types";
import type { LeaveTypeCreateCommand, LeaveTypeUpdateCommand } from "./use.leave";

const SortOrderTextSchema = z
    .string({ message: "Urutan harus berupa angka" })
    .trim()
    .superRefine((text, ctx) => {
        if (text === "") return;
        if (!/^-?\d+$/.test(text)) return ctx.addIssue({ code: "custom", message: "Urutan harus bilangan bulat" });
        const checked = LeaveTypeSortOrderSchema.safeParse(Number(text));
        if (!checked.success) for (const issue of checked.error.issues) ctx.addIssue({ code: "custom", message: issue.message });
    });

export const LeaveTypeFormSchema = z.object({
    code: LeaveTypeCodeSchema,
    name: LeaveTypeNameSchema,
    sort_order: SortOrderTextSchema,
    deducts: LeaveDeductsSchema,
    paid: z.boolean(),
    document_rule: LeaveDocumentRuleSchema,
    count_basis: LeaveCountBasisSchema,
    allows_half_day: z.boolean(),
    excuses_attendance: z.boolean(),
    eligible_gender: z.enum(["ALL", "FEMALE"], { message: "Khusus gender tidak valid" }),
});
export type LeaveTypeFormValues = z.input<typeof LeaveTypeFormSchema>;

/** First values of a new type. HR changes them before it saves. */
export const leaveTypeFormDefaults = (): LeaveTypeFormValues => ({
    code: "",
    name: "",
    sort_order: "",
    deducts: "ANNUAL",
    paid: true,
    document_rule: "NEVER",
    count_basis: "WORK_DAYS",
    allows_half_day: false,
    excuses_attendance: true,
    eligible_gender: "ALL",
});

export const leaveTypeToFormValues = (type: LeaveTypeDTO): LeaveTypeFormValues => ({
    code: type.code,
    name: type.name,
    sort_order: String(type.sort_order),
    deducts: type.deducts,
    paid: type.paid,
    document_rule: type.document_rule,
    count_basis: type.count_basis,
    allows_half_day: type.allows_half_day,
    excuses_attendance: type.excuses_attendance,
    eligible_gender: type.eligible_gender ?? "ALL",
});

export const toLeaveTypeCreateCommand = (values: z.output<typeof LeaveTypeFormSchema>): LeaveTypeCreateCommand => ({
    code: values.code,
    name: values.name,
    ...(values.sort_order === "" ? {} : { sort_order: Number(values.sort_order) }),
    deducts: values.deducts,
    paid: values.paid,
    document_rule: values.document_rule,
    count_basis: values.count_basis,
    allows_half_day: values.allows_half_day,
    excuses_attendance: values.excuses_attendance,
    ...(values.eligible_gender === "ALL" ? {} : { eligible_gender: values.eligible_gender }),
});

/** Only the fields that differ from the loaded type. `code` never goes (BR12). An empty result means no change. */
export function toLeaveTypeUpdateCommand(values: z.output<typeof LeaveTypeFormSchema>, initial: LeaveTypeFormValues): LeaveTypeUpdateCommand {
    const command: LeaveTypeUpdateCommand = {};
    if (values.name !== initial.name) command.name = values.name;
    if (values.sort_order !== initial.sort_order && values.sort_order !== "") command.sort_order = Number(values.sort_order);
    if (values.deducts !== initial.deducts) command.deducts = values.deducts;
    if (values.paid !== initial.paid) command.paid = values.paid;
    if (values.document_rule !== initial.document_rule) command.document_rule = values.document_rule;
    if (values.count_basis !== initial.count_basis) command.count_basis = values.count_basis;
    if (values.allows_half_day !== initial.allows_half_day) command.allows_half_day = values.allows_half_day;
    if (values.excuses_attendance !== initial.excuses_attendance) command.excuses_attendance = values.excuses_attendance;
    if (values.eligible_gender !== initial.eligible_gender) command.eligible_gender = values.eligible_gender === "ALL" ? null : values.eligible_gender;
    return command;
}
