import type { MiddlewareHandler } from "hono";
import { ForbiddenError } from "../lib/errors.js";
import { canStartActAs, readActAsActor } from "../lib/rbac/act-as-scope.js";
import type { RequestUser } from "../types/index.js";

/**
 * BR7, BR8: refuses an act-as session before the handler. Put it after `requirePerm`
 * and before `validate`, so an unauthorized call still answers 403 FORBIDDEN first (plan N4).
 */
export const forbidActAs: MiddlewareHandler<{ Variables: { user: RequestUser } }> = async (c, next) => {
    if (c.get("user")?.act) {
        throw new ForbiddenError("Aksi ini tidak tersedia saat act-as", "ACT_AS_BLOCKED");
    }
    await next();
};

/**
 * S01 for `me/act-as` (BSEC001 does not scan `me/`): the caller holds a grant with a Division,
 * or a system Position. Read from the database, never from the token. An act-as token never
 * starts or lists act-as: no nesting (ASSUMPTION A1).
 */
export const requireActAsCapability: MiddlewareHandler<{ Variables: { user: RequestUser } }> = async (c, next) => {
    const user = c.get("user");
    if (user.act) {
        throw new ForbiddenError("Act-as tidak dapat dimulai dari sesi act-as", "ACT_AS_BLOCKED");
    }
    const actor = await readActAsActor(user.id);
    if (!actor || !canStartActAs(actor)) {
        throw new ForbiddenError("Akun Anda tidak memiliki izin act-as", "ACT_AS_NOT_ELIGIBLE");
    }
    await next();
};
