import type { Context } from "hono";
import { sendSuccess } from "../../../../lib/api.response.js";
import { logActivity } from "../../../../lib/activity-logger.js";
import { getValidated } from "../../../../lib/validator.js";
import type { RequestUser } from "../../../../types/index.js";
import type { ParamUserDTO } from "../user.schema.js";
import type { RequestActAsGrantDTO } from "./act-as-grant.schema.js";
import * as GrantService from "./act-as-grant.service.js";

type GrantContext = Context<{ Variables: { user: RequestUser } }>;

export async function getGrantHandler(c: GrantContext) {
    const { id } = getValidated<ParamUserDTO>(c, "param");
    return sendSuccess(c, await GrantService.getGrant(id, { id: c.var.user.id, email: c.var.user.email }));
}

export async function setGrantHandler(c: GrantContext) {
    const { id } = getValidated<ParamUserDTO>(c, "param");
    const body = getValidated<RequestActAsGrantDTO>(c, "json");
    const { grant, target_email, before } = await GrantService.setGrant(id, body, { id: c.var.user.id, email: c.var.user.email });
    // S14: the Division set before and after, in the activity log.
    const lines = [
        ...GrantService.grantLogLines("Act-as grant diatur:", target_email, "sebelum", before),
        ...GrantService.grantLogLines("Act-as grant diatur:", target_email, "sesudah", grant.divisions.map((division) => division.name)),
    ];
    for (const line of lines) await logActivity(c, "UPDATE", line);
    return sendSuccess(c, grant);
}

export async function revokeGrantHandler(c: GrantContext) {
    const { id } = getValidated<ParamUserDTO>(c, "param");
    const { target_email, before } = await GrantService.revokeGrant(id, { id: c.var.user.id, email: c.var.user.email });
    for (const line of GrantService.grantLogLines("Act-as grant dicabut:", target_email, "sebelum", before)) {
        await logActivity(c, "UPDATE", line);
    }
    return sendSuccess(c, { message: "Act-as grant dicabut" });
}
