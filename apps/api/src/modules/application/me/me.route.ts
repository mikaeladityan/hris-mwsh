import { Hono } from "hono";
import { bodyLimit } from "hono/body-limit";
import { validate } from "../../../lib/validator.js";
import { PayloadTooLargeError } from "../../../lib/errors.js";
import { forbidActAs } from "../../../middleware/act-as.js";
import {
    getProfileHandler,
    updateProfileHandler,
    uploadPhotoHandler,
    deletePhotoHandler,
    changePasswordHandler,
} from "./me.controller.js";
import {
    RequestMeProfileSchema,
    RequestMePasswordSchema,
} from "./me.schema.js";

import actAsRoute from "./act-as/act-as.route.js";
import addressRoute from "./address/address.route.js";
import notificationRoute from "./notification/notification.route.js";
import signatureRoute from "./signature/signature.route.js";

const meRoute = new Hono();

meRoute.get("/", getProfileHandler);
meRoute.patch(
    "/",
    forbidActAs,
    validate("json", RequestMeProfileSchema.partial()),
    updateProfileHandler,
);
meRoute.post(
    "/photo",
    forbidActAs,
    bodyLimit({
        maxSize: 6 * 1024 * 1024,
        onError: () => { throw new PayloadTooLargeError("Ukuran multipart foto melebihi batas"); },
    }),
    uploadPhotoHandler,
);
meRoute.delete("/photo", forbidActAs, deletePhotoHandler);
meRoute.patch(
    "/password",
    forbidActAs,
    validate("json", RequestMePasswordSchema),
    changePasswordHandler,
);

meRoute.route("/act-as", actAsRoute);
meRoute.route("/addresses", addressRoute);
meRoute.route("/notifications", notificationRoute);
meRoute.route("/signature", signatureRoute);

export default meRoute;
