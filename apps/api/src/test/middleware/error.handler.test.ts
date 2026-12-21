import { describe, expect, test } from "bun:test";
import { Hono } from "hono";
import { HTTPException } from "hono/http-exception";
import { errorHandler } from "../../middleware/error.handler.js";
import {
  ConflictError,
  ForbiddenError,
  NotFoundError,
  ServiceUnavailableError,
  ValidationError,
} from "../../lib/errors.js";

function buildApp(): Hono {
  const app = new Hono();
  app.onError(errorHandler);
  app.get("/validation-400", () => {
    throw new ValidationError("Validasi gagal", [{ path: ["name"], code: "custom" }], 400);
  });
  app.get("/validation-422", () => {
    throw new ValidationError("Validasi gagal", [{ path: ["name"], code: "custom" }]);
  });
  app.get("/conflict", () => {
    throw new ConflictError("Versi berubah", "STALE_PURCHASE_ORDER_VERSION");
  });
  app.get("/not-found", () => {
    throw new NotFoundError("Tidak ditemukan");
  });
  app.get("/forbidden", () => {
    throw new ForbiddenError("Tidak diizinkan");
  });
  app.get("/busy", () => {
    throw new ServiceUnavailableError("Sibuk", "INTEGRATION_BUSY", 1);
  });
  app.get("/unavailable", () => {
    throw new ServiceUnavailableError("Tidak tersedia");
  });
  app.get("/http", () => {
    throw new HTTPException(418, { message: "Teapot" });
  });
  app.get("/plain", () => {
    throw new Error("private stack detail");
  });
  app.notFound((c) => c.json({
    success: false,
    error: "Not Found",
    message: "The requested resource does not exist",
    code: "NOT_FOUND",
    path: c.req.path,
    method: c.req.method,
    requestId: undefined,
  }, 404));
  return app;
}

describe("canonical error envelope", () => {
  for (const [path, status, code] of [
    ["/validation-400", 400, "VALIDATION_ERROR"],
    ["/validation-422", 422, "VALIDATION_ERROR"],
    ["/conflict", 409, "STALE_PURCHASE_ORDER_VERSION"],
    ["/not-found", 404, "NOT_FOUND"],
    ["/forbidden", 403, "FORBIDDEN"],
    ["/busy", 503, "INTEGRATION_BUSY"],
    ["/unavailable", 503, "SERVICE_UNAVAILABLE"],
    ["/http", 418, "HTTP_EXCEPTION"],
    ["/plain", 500, "INTERNAL_SERVER_ERROR"],
  ] as const) {
    test(`${path} has the canonical fields`, async () => {
      const response = await buildApp().request(path);
      const body = await response.json() as Record<string, unknown>;
      expect(response.status).toBe(status);
      expect(body.success).toBe(false);
      expect(typeof body.error).toBe("string");
      expect(typeof body.message).toBe("string");
      expect(body.code).toBe(code);
      expect(body).not.toHaveProperty("errors");
      if (path === "/plain") expect(body.message).toBe("Internal Server Error");
      if (path.startsWith("/validation")) expect(body).toHaveProperty("details");
    });
  }

  test("ConflictError forwards details when given and omits the key otherwise", async () => {
    const app = buildApp();
    app.get("/conflict-details", () => {
      throw new ConflictError("Bentrok", "CONFLICT", [{ path: ["a"], message: "m" }]);
    });
    const withDetails = await (await app.request("/conflict-details")).json() as Record<string, unknown>;
    expect(withDetails.details).toEqual([{ path: ["a"], message: "m" }]);
    const without = await (await app.request("/conflict")).json() as Record<string, unknown>;
    expect(without).not.toHaveProperty("details");
    const notFound = await (await app.request("/not-found")).json() as Record<string, unknown>;
    expect(notFound).not.toHaveProperty("details");
  });

  test("ServiceUnavailableError sets Retry-After only when retryAfterSeconds is given", async () => {
    expect((await buildApp().request("/busy")).headers.get("Retry-After")).toBe("1");
    expect((await buildApp().request("/unavailable")).headers.get("Retry-After")).toBeNull();
  });

  test("notFound retains path and method", async () => {
    const response = await buildApp().request("/missing", { method: "POST" });
    const body = await response.json() as Record<string, unknown>;
    expect(response.status).toBe(404);
    expect(body.code).toBe("NOT_FOUND");
    expect(body.path).toBe("/missing");
    expect(body.method).toBe("POST");
  });
});
