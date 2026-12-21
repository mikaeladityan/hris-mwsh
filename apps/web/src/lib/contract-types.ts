// Names for the generated wire types of `@hris/contract` (ADR 0032 §3, §5). Every alias points at the generated type;
// a field change in `openapi.yaml` flows through here to the web at type check. This file declares no wire shape:
// do not write a field list here. A runtime Zod schema is for forms only (`@hris/shared`).
import type { components, paths } from "@hris/contract/api.gen";

export type Schema<K extends keyof components["schemas"]> = components["schemas"][K];

type Operation<P extends keyof paths, M extends keyof paths[P]> = NonNullable<paths[P][M]>;
/** The query of one operation, as the generated `parameters.query`. */
export type OperationQuery<P extends keyof paths, M extends keyof paths[P]> =
  Operation<P, M> extends { parameters: { query?: infer Q } } ? NonNullable<Q> : never;

// ── Auth ──
export type RequestLoginDTO = Schema<"RequestLogin">;
export type ResponseAuthMeDTO = Schema<"ResponseAuthMe">;

// ── Activity log ──
export type LogActivity = Schema<"LogActivity">;
export type ResponseActivityLogDTO = Schema<"ResponseActivityLog">;
export type ResponseActivityLogListDTO = Schema<"ResponseActivityLogList">;

// ── Master ──
export type ResponseMasterUserDTO = Schema<"ResponseMasterUser">;
export type QueryMasterUserDTO = OperationQuery<"/api/app/master/users", "get">;

// ── Me ──
export type ResponseMeProfileDTO = Schema<"ResponseMeProfile">;
export type RequestMeProfileDTO = Schema<"RequestMeProfile">;
export type RequestMePasswordDTO = Schema<"RequestMePassword">;
export type ResponsePhotoDTO = Schema<"ResponsePhoto">;
export type ResponseOkDTO = Schema<"OkResult">;
export type ResponseActAsStatusDTO = Schema<"ResponseActAsStatus">;
export type ResponseActAsTargetDTO = Schema<"ResponseActAsTarget">;
export type ResponseActAsTargetListDTO = Schema<"ResponseActAsTargetList">;
export type QueryActAsTargetDTO = OperationQuery<"/api/app/me/act-as/targets", "get">;
export type RequestActAsSessionStartDTO = Schema<"RequestActAsSessionStart">;
export type ResponseActAsSessionDTO = Schema<"ResponseActAsSession">;
export type ResponseActAsSessionEndDTO = Schema<"ResponseActAsSessionEnd">;
export type ResponseAddressItemDTO = Schema<"ResponseAddress">;
export type ResponseAddressListDTO = ResponseAddressItemDTO[];
export type RequestAddressUpdateDTO = Schema<"RequestAddressUpdate">;
export type ResponseNotificationDTO = Schema<"ResponseNotification">;
export type ResponseNotificationListDTO = Schema<"ResponseNotificationList">;
export type ResponseNotificationUnreadCountDTO = Schema<"ResponseNotificationUnreadCount">;
export type QueryNotificationDTO = OperationQuery<"/api/app/me/notifications", "get">;
export type ResponseSignatureDTO = Schema<"ResponseSignature">;

// ── User ──
export type ResponseUserDTO = Schema<"ResponseUser">;
export type ResponseUserListItemDTO = Schema<"ResponseUserListItem">;
export type ResponseUserListDTO = Schema<"ResponseUserList">;
export type ResponseRoleOptionDTO = Schema<"ResponseRoleOption">;
export type RequestUserCreateDTO = Schema<"RequestUserCreate">;
export type RequestUserProfileDTO = Schema<"RequestUserProfile">;
export type RequestUserRoleDTO = Schema<"RequestUserRole">;
export type RequestUserStatusDTO = Schema<"RequestUserStatus">;
export type RequestUserPasswordDTO = Schema<"RequestUserPassword">;
export type ResponseActAsGrantDTO = Schema<"ResponseActAsGrant">;
export type RequestActAsGrantDTO = Schema<"RequestActAsGrant">;

// ── RBAC ──
export type ResponseDivisionDTO = Schema<"ResponseDivision">;
export type ResponseDivisionListDTO = Schema<"ResponseDivisionList">;
export type ResponseDivisionTreeRoleDTO = Schema<"ResponseDivisionTreeRole">;
export type ResponseDivisionTreeNodeDTO = Schema<"ResponseDivisionTreeNode">;
export type RequestDivisionDTO = Schema<"RequestDivision">;
export type RequestDivisionUpdateDTO = Schema<"RequestDivisionUpdate">;
export type QueryDivisionDTO = OperationQuery<"/api/app/rbac/divisions", "get">;
export type ResponsePositionDTO = Schema<"ResponsePosition">;
export type RequestPositionDTO = Schema<"RequestPosition">;
export type RequestPositionUpdateDTO = Schema<"RequestPositionUpdate">;
export type RequestPositionOrderDTO = Schema<"RequestPositionOrder">;
export type QueryPositionDTO = OperationQuery<"/api/app/rbac/positions", "get">;
export type ResponseRoleDTO = Schema<"ResponseRole">;
export type ResponseRoleListDTO = Schema<"ResponseRoleList">;
export type RequestRoleDTO = Schema<"RequestRole">;
export type RequestRolePermissionDTO = Schema<"RequestRolePermission">;
export type QueryRoleDTO = OperationQuery<"/api/app/rbac/roles", "get">;
export type ResponsePermissionItemDTO = Schema<"ResponsePermissionItem">;
export type ResponseRbacAccountDTO = Schema<"ResponseRbacAccount">;
export type ResponseRbacAccountListDTO = Schema<"ResponseRbacAccountList">;
export type RequestRbacAccountRoleDTO = Schema<"RequestRbacAccountRole">;
export type QueryRbacAccountDTO = OperationQuery<"/api/app/rbac/accounts", "get">;
