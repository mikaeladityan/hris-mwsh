import type { ResponseActAsSessionDTO } from "@/lib/contract-types";

// The BFF keeps the act-as token in the Redis session (ADR 0033 §3), so the browser gets the session without `tokens`
// (BR2, AC3). `openActAs` in `session-call.server.ts` builds that answer; this type is the generated session without it.
export type ResponseActAsOpenDTO = Omit<ResponseActAsSessionDTO, "tokens">;
