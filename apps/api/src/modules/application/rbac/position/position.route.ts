import { Hono } from "hono";
import { requireAnyPerm, requirePerm } from "../../../../middleware/permission.js";
import { validate } from "../../../../lib/validator.js";
import { RBAC_BODY_LIMIT, RBAC_READ_KEYS } from "../rbac.shared.js";
import {
    ParamPositionSchema,
    QueryPositionSchema,
    RequestPositionOrderSchema,
    RequestPositionSchema,
} from "./position.schema.js";
import {
    createPositionHandler,
    deletePositionHandler,
    listPositionsHandler,
    reorderPositionsHandler,
    updatePositionHandler,
} from "./position.controller.js";
import type { RequestUser } from "../../../../types/index.js";

const positionRoute = new Hono<{ Variables: { user: RequestUser } }>();

positionRoute.get("/", requireAnyPerm(...RBAC_READ_KEYS), validate("query", QueryPositionSchema), listPositionsHandler);
// The Role form creates a Position inline, so role:manage may create (spec §8).
positionRoute.post(
    "/",
    requireAnyPerm("system:position:manage", "system:role:manage"),
    validate("json", RequestPositionSchema),
    createPositionHandler,
);
positionRoute.put(
    "/order",
    requirePerm("system:position:manage"),
    RBAC_BODY_LIMIT,
    validate("json", RequestPositionOrderSchema),
    reorderPositionsHandler,
);
positionRoute.patch(
    "/:id",
    requirePerm("system:position:manage"),
    validate("param", ParamPositionSchema),
    validate("json", RequestPositionSchema.partial()),
    updatePositionHandler,
);
positionRoute.delete(
    "/:id",
    requirePerm("system:position:manage"),
    validate("param", ParamPositionSchema),
    deletePositionHandler,
);

export default positionRoute;
