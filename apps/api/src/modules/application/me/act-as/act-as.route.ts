import { Hono } from "hono";
import { forbidActAs, requireActAsCapability } from "../../../../middleware/act-as.js";
import { validate } from "../../../../lib/validator.js";
import { QueryActAsTargetSchema, RequestActAsSessionStartSchema } from "./act-as.schema.js";
import {
    endSessionHandler,
    listTargetsHandler,
    resumeSessionHandler,
    startSessionHandler,
    statusHandler,
} from "./act-as.controller.js";
import type { RequestUser } from "../../../../types/index.js";

// Self-service under `me/` (S01, BSEC001 skips it). `requireActAsCapability` carries S01 for the routes that
// list or start; status and end read or end only the caller's own session, so they need no guard (api.md).
const actAsRoute = new Hono<{ Variables: { user: RequestUser } }>();

actAsRoute.get("/", statusHandler);
actAsRoute.get("/targets", requireActAsCapability, validate("query", QueryActAsTargetSchema), listTargetsHandler);
actAsRoute.post("/session", requireActAsCapability, validate("json", RequestActAsSessionStartSchema), startSessionHandler);
// Resume has no capability guard: an actor whose grant is gone must still reach the BR10 check that ends its
// session. "Own token only" stays (no nesting, AB8).
actAsRoute.post("/session/resume", forbidActAs, resumeSessionHandler);
actAsRoute.delete("/session", endSessionHandler);

export default actAsRoute;
