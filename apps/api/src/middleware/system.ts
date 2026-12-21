import type { MiddlewareHandler } from "hono";
import { ForbiddenError } from "../lib/errors.js";
import type { RequestUser } from "../types/index.js";

export const requireSystem: MiddlewareHandler<{
    Variables: { user: RequestUser };
}> = async (c, next) => {
    const user = c.get("user");
    if (!user.is_system) {
        throw new ForbiddenError(
            "Akses terbatas untuk Developer atau System position",
        );
    }
    await next();
};
