import type { Context } from "hono";
import { sendSuccess } from "../../../../lib/api.response.js";
import { getValidated } from "../../../../lib/validator.js";
import { listMasterUsers } from "./user.service.js";
import type { QueryMasterUserDTO } from "./user.schema.js";

export async function listMasterUsersHandler(c: Context) {
  const query = getValidated<QueryMasterUserDTO>(c, "query");
  return sendSuccess(c, await listMasterUsers(query));
}
