import { Hono } from "hono";
import { requirePerm } from "../../../middleware/permission.js";
import { validate } from "../../../lib/validator.js";
import {
  QueryUserSchema,
  RequestUserSchema,
  ParamUserSchema,
} from "./user.schema.js";
import {
  listUsersHandler,
  listRoleOptionsHandler,
  getUserHandler,
  createUserHandler,
  updateUserProfileHandler,
  changeUserRoleHandler,
  changeUserStatusHandler,
  resetUserPasswordHandler,
  hardDeleteUserHandler,
} from "./user.controller.js";
import actAsGrantRoute from "./act-as-grant/act-as-grant.route.js";
import type { RequestUser } from "../../../types/index.js";

const userRoute = new Hono<{ Variables: { user: RequestUser } }>();

userRoute.get(    "/",
  requirePerm("user:read"),
  validate("query", QueryUserSchema),
  listUsersHandler);

userRoute.get(    "/role-options",
  requirePerm("user:read"),
  listRoleOptionsHandler);

userRoute.get(    "/:id",
  requirePerm("user:read"),
  validate("param", ParamUserSchema),
  getUserHandler);

userRoute.post(   "/",
  requirePerm("user:create"),
  validate("json",  RequestUserSchema.omit({ status: true })),
  createUserHandler);

userRoute.patch(  "/:id/profile",
  requirePerm("user:update"),
  validate("param", ParamUserSchema),
  validate("json",  RequestUserSchema.pick({ first_name: true, last_name: true }).partial()
    .refine((d) => Object.keys(d).some((k) => d[k as keyof typeof d] !== undefined), { message: 'Minimal satu field harus diisi' })),
  updateUserProfileHandler);

userRoute.patch(  "/:id/role",
  requirePerm("user:update"),
  validate("param", ParamUserSchema),
  validate("json",  RequestUserSchema.pick({ role_id: true })),
  changeUserRoleHandler);

userRoute.patch(  "/:id/status",
  requirePerm("user:update"),
  validate("param", ParamUserSchema),
  validate("json",  RequestUserSchema.pick({ status: true })),
  changeUserStatusHandler);

userRoute.post(   "/:id/reset-password",
  requirePerm("user:update"),
  validate("param", ParamUserSchema),
  validate("json",  RequestUserSchema.pick({ password: true })),
  resetUserPasswordHandler);

userRoute.delete( "/:id/hard",
  requirePerm("user:delete"),
  validate("param", ParamUserSchema),
  hardDeleteUserHandler);

userRoute.route("/:id/act-as-grant", actAsGrantRoute);

export default userRoute;
