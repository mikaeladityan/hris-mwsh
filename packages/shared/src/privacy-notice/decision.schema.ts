import { z } from "zod";
import { EmployeeReasonSchema } from "../employee/common.schema.js";
import type { ContractSchema } from "../lib/contract.js";

// Form of the reject dialog of a review step (docs/modules/privacy-notice/api.md endpoint 8). The reason is required,
// 1 to 500 characters. Approve sends no body, so it has no schema.
export const RequestPrivacyNoticeRejectSchema = z.object({ reason: EmployeeReasonSchema }).strict();
export type RequestPrivacyNoticeRejectFormValues = z.input<typeof RequestPrivacyNoticeRejectSchema>;

export const toRequestPrivacyNoticeReject = (values: z.output<typeof RequestPrivacyNoticeRejectSchema>) =>
  ({ reason: values.reason }) satisfies ContractSchema<"RequestPrivacyNoticeReject">;
