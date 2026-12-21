import type { MiddlewareHandler } from "hono";
import prisma from "../config/prisma.js";
import { UnauthorizedError, ForbiddenError } from "../lib/errors.js";
import type { AuthAccount } from "./auth.js";
import type { RequestUser } from "../types/index.js";

/**
 * N1: the status of the token account comes from `authenticate`, so this middleware reads it only when the user is
 * not that account (act-as: the target's status is not in the token account). Any other status than ACTIVE is 403.
 */
export const requireActive: MiddlewareHandler<{
    Variables: { user: RequestUser; authAccount?: AuthAccount };
}> = async (c, next) => {
    const user = c.get("user");
    const checked = c.get("authAccount");
    if (checked?.id === user.id) {
        if (checked.status !== "ACTIVE") {
            throw new ForbiddenError("Account is not active");
        }
        await next();
        return;
    }

    const account = await prisma.account.findUnique({
        where: { id: user.id },
        select: { status: true },
    });
    if (!account) {
        throw new UnauthorizedError("Account not found");
    }
    if (account.status !== "ACTIVE") {
        throw new ForbiddenError("Account is not active");
    }
    await next();
};
