import { Hono } from "hono";
import masterUserRoute from "./user/user.route.js";

const masterRoute = new Hono();

masterRoute.route("/users", masterUserRoute);

export default masterRoute;
