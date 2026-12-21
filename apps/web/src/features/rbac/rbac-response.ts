import type { ZodType } from "zod";
import { ApiClientError } from "@/lib/api-error";

const INVALID_RESPONSE = "Respons server tidak valid. Muat ulang halaman, lalu coba lagi.";

/** Parse an API body with its shared schema. Dates become `Date`; unknown fields are dropped. */
export function parseRbacResponse<T>(schema: ZodType<T>, value: unknown): T {
    const parsed = schema.safeParse(value);
    if (!parsed.success) throw new ApiClientError(502, INVALID_RESPONSE);
    return parsed.data;
}
