import { Hono } from "hono";
import { validate } from "../../../../lib/validator.js";
import { forbidActAs } from "../../../../middleware/act-as.js";
import { z } from "zod";
import {
    RequestAddressSchema,
    RequestAddressParamSchema,
} from "./address.schema.js";
import {
    listAddressesHandler,
    createAddressHandler,
    updateAddressHandler,
    deleteAddressHandler,
    setDefaultAddressHandler,
} from "./address.controller.js";

const addressRoute = new Hono();

addressRoute.get("/", listAddressesHandler);

addressRoute.post(
    "/",
    forbidActAs,
    validate("json", RequestAddressSchema),
    createAddressHandler,
);

addressRoute.patch(
    "/:id",
    forbidActAs,
    validate("param", RequestAddressParamSchema),
    validate("json", RequestAddressSchema.partial().extend({ is_default: z.boolean().optional() })),
    updateAddressHandler,
);

addressRoute.delete(
    "/:id",
    forbidActAs,
    validate("param", RequestAddressParamSchema),
    deleteAddressHandler,
);

addressRoute.patch(
    "/:id/default",
    forbidActAs,
    validate("param", RequestAddressParamSchema),
    setDefaultAddressHandler,
);

export default addressRoute;
