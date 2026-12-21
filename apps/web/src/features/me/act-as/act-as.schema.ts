import type { z } from "zod";
import { ResponseActAsSessionSchema } from "@hris/shared/me/act-as/act-as.schema";

// The BFF keeps the act-as token in the Redis session (ADR 0033 §3), so the browser gets the session without `tokens`
// (BR2, AC3). The schema drops the field if an answer ever carries it.
export const ResponseActAsOpenSchema = ResponseActAsSessionSchema.omit({ tokens: true });
export type ResponseActAsOpenDTO = z.infer<typeof ResponseActAsOpenSchema>;
