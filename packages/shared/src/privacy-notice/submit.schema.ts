import { z } from "zod";
import { EmployeeIdempotencyKeySchema } from "../employee/common.schema.js";
import type { ContractSchema } from "../lib/contract.js";

// Body of the submit action (docs/modules/privacy-notice/api.md endpoint 6). The web hook sets one key per submission
// (S11); the user never sees it.
export const RequestPrivacyNoticeSubmitSchema = z.object({ idempotency_key: EmployeeIdempotencyKeySchema }).strict();
export type RequestPrivacyNoticeSubmitFormValues = z.input<typeof RequestPrivacyNoticeSubmitSchema>;

export const toRequestPrivacyNoticeSubmit = (values: z.output<typeof RequestPrivacyNoticeSubmitSchema>) =>
  ({ idempotency_key: values.idempotency_key }) satisfies ContractSchema<"RequestPrivacyNoticeSubmit">;
