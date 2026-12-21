import { STATUS } from "@hris/shared/enums";
import {
    RequestUserSchema,
    type RequestUserDTO,
    ResponseUserSchema,
    type ResponseUserDTO,
    QueryUserSchema,
    type QueryUserDTO,
} from "@hris/shared/user/user.schema";

export { RequestUserSchema, type RequestUserDTO };
export { ResponseUserSchema, type ResponseUserDTO };
export { QueryUserSchema, type QueryUserDTO };

export const STATUS_OPTIONS = STATUS.map((s) => ({ value: s, label: s }));
export { STATUS as USER_STATUS };
