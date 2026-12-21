import { STATUS } from "@hris/shared/enums";

// The dialog schemas and the list filter stay in @hris/shared (forms only); the answer and request types are generated.
export { RequestUserSchema, QueryUserSchema, type QueryUserDTO } from "@hris/shared/user/user.schema";
export type {
    RequestUserCreateDTO,
    RequestUserProfileDTO,
    RequestUserRoleDTO,
    RequestUserStatusDTO,
    ResponseUserDTO,
} from "@/lib/contract-types";

export const STATUS_OPTIONS = STATUS.map((s) => ({ value: s, label: s }));
export { STATUS as USER_STATUS };
