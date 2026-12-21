import type { ResponseMasterUserDTO } from "@hris/shared/master/user/user.schema";

export {
    QueryMasterUserSchema,
    type QueryMasterUserDTO,
    ResponseMasterUserSchema,
    type ResponseMasterUserDTO,
} from "@hris/shared/master/user/user.schema";

export const masterUserLabel = (u: Pick<ResponseMasterUserDTO, "first_name" | "last_name">): string =>
    [u.first_name, u.last_name].filter(Boolean).join(" ");
