import type { ResponseMasterUserDTO } from "@/lib/contract-types";

// The wire types are generated (`@hris/contract`); the list query is built in `user.queries.ts`.
export type { QueryMasterUserDTO, ResponseMasterUserDTO } from "@/lib/contract-types";

export const masterUserLabel = (u: Pick<ResponseMasterUserDTO, "first_name" | "last_name">): string =>
    [u.first_name, u.last_name].filter(Boolean).join(" ");
