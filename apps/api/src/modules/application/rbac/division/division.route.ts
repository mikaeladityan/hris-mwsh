import { Hono } from "hono";
import { requireAnyPerm, requirePerm } from "../../../../middleware/permission.js";
import { validate } from "../../../../lib/validator.js";
import { RBAC_READ_KEYS } from "../rbac.shared.js";
import {
    ChangeVisibilityQuerySchema,
    ParamDivisionSchema,
    QueryDivisionSchema,
    RequestDivisionSchema,
} from "./division.schema.js";
import {
    changeVisibilitiesDivisionHandler,
    createDivisionHandler,
    getDivisionHandler,
    getDivisionTreeHandler,
    hardDeleteDivisionHandler,
    listDivisionsHandler,
    updateDivisionHandler,
} from "./division.controller.js";
import type { RequestUser } from "../../../../types/index.js";

const divisionRoute = new Hono<{ Variables: { user: RequestUser } }>();

divisionRoute.get("/", requireAnyPerm(...RBAC_READ_KEYS), validate("query", QueryDivisionSchema), listDivisionsHandler);
// Register /tree before /:id — Hono matches top-down.
divisionRoute.get("/tree", requireAnyPerm(...RBAC_READ_KEYS), getDivisionTreeHandler);
divisionRoute.get("/:id", requireAnyPerm(...RBAC_READ_KEYS), validate("param", ParamDivisionSchema), getDivisionHandler);

divisionRoute.post(
    "/",
    requirePerm("system:division:manage"),
    validate("json", RequestDivisionSchema),
    createDivisionHandler,
);
divisionRoute.patch(
    "/:id",
    requirePerm("system:division:manage"),
    validate("param", ParamDivisionSchema),
    validate("json", RequestDivisionSchema.partial()),
    updateDivisionHandler,
);
divisionRoute.patch(
    "/:id/visibility",
    requirePerm("system:division:manage"),
    validate("param", ParamDivisionSchema),
    validate("query", ChangeVisibilityQuerySchema),
    changeVisibilitiesDivisionHandler,
);
divisionRoute.delete(
    "/:id/hard",
    requirePerm("system:division:manage"),
    validate("param", ParamDivisionSchema),
    hardDeleteDivisionHandler,
);

export default divisionRoute;
