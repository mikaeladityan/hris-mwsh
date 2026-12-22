import { z } from "zod";
import { EmployeeGuidSchema } from "../employee/common.schema.js";
import type { ContractSchema } from "../lib/contract.js";

// Body of the acknowledgement (docs/modules/privacy-notice/api.md endpoint 10). It has no employee id (BR12): the
// server finds the employee of the token account. The hash is the SHA-256 of the version, 64 lower-case hex characters.
export const RequestMePrivacyNoticeAcknowledgementSchema = z
  .object({
    version_id: EmployeeGuidSchema,
    content_hash: z
      .string({ message: "Hash harus berupa teks" })
      .regex(/^[0-9a-f]{64}$/, "Hash tidak valid"),
  })
  .strict();
export type RequestMePrivacyNoticeAcknowledgementFormValues = z.input<typeof RequestMePrivacyNoticeAcknowledgementSchema>;

export const toRequestMePrivacyNoticeAcknowledgement = (values: z.output<typeof RequestMePrivacyNoticeAcknowledgementSchema>) =>
  ({
    version_id: values.version_id,
    content_hash: values.content_hash,
  }) satisfies ContractSchema<"RequestMePrivacyNoticeAcknowledgement">;
