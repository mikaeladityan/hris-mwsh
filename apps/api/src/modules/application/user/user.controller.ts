import type { Context } from "hono";
import { sendSuccess } from "../../../lib/api.response.js";
import { getValidated } from "../../../lib/validator.js";
import { logActivity } from "../../../lib/activity-logger.js";
import * as UserService from "./user.service.js";
import type {
  QueryUserDTO,
  RequestUserDTO,
  ParamUserDTO,
} from "./user.schema.js";
import type { RequestUser } from "../../../types/index.js";

export async function listUsersHandler(c: Context<{ Variables: { user: RequestUser } }>) {
  const query = getValidated<QueryUserDTO>(c, "query");
  return sendSuccess(c, await UserService.list(query, c.var.user.id));
}

export async function listRoleOptionsHandler(c: Context) {
  return sendSuccess(c, await UserService.listRoleOptions());
}

export async function getUserHandler(c: Context) {
  const { id } = getValidated<ParamUserDTO>(c, "param");
  return sendSuccess(c, await UserService.getById(id));
}

export async function createUserHandler(c: Context<{ Variables: { user: RequestUser } }>) {
  const body = getValidated<Omit<RequestUserDTO, 'status'>>(c, "json");
  const result = await UserService.create(body, c.var.user.id);
  await logActivity(c, "CREATE", `User created: ${result.email} (${result.role.name})`);
  return sendSuccess(c, result, 201);
}

export async function updateUserProfileHandler(c: Context) {
  const { id } = getValidated<ParamUserDTO>(c, "param");
  const body = getValidated<Partial<Pick<RequestUserDTO, 'first_name' | 'last_name'>>>(c, "json");
  const result = await UserService.update(id, body, c.var.user.id);
  await logActivity(c, "UPDATE", `User profile updated: ${result.id}`);
  return sendSuccess(c, result);
}

export async function changeUserRoleHandler(c: Context<{ Variables: { user: RequestUser } }>) {
  const { id } = getValidated<ParamUserDTO>(c, "param");
  const body = getValidated<Pick<RequestUserDTO, 'role_id'>>(c, "json");
  const result = await UserService.changeRole(id, body, c.var.user.id);
  await logActivity(c, "UPDATE", `User role changed: ${id} → ${result.role.name}`);
  return sendSuccess(c, result);
}

export async function changeUserStatusHandler(c: Context) {
  const { id } = getValidated<ParamUserDTO>(c, "param");
  const body = getValidated<Pick<RequestUserDTO, 'status'>>(c, "json");
  const result = await UserService.changeStatus(id, body, c.var.user.id);
  await logActivity(c, "UPDATE", `User status changed: ${id} → ${result.status}`);
  return sendSuccess(c, result);
}

export async function resetUserPasswordHandler(c: Context) {
  const { id } = getValidated<ParamUserDTO>(c, "param");
  const { password } = getValidated<Pick<RequestUserDTO, "password">>(c, "json");
  const result = await UserService.resetPassword(id, password, c.var.user.id);
  await logActivity(c, "UPDATE", `User password reset: ${id}`);
  return sendSuccess(c, result);
}

export async function hardDeleteUserHandler(c: Context) {
  const { id } = getValidated<ParamUserDTO>(c, "param");
  const result = await UserService.hardDelete(id, c.var.user.id);
  await logActivity(c, "CLEAN", `User hard-deleted: ${id}`);
  return sendSuccess(c, result);
}
