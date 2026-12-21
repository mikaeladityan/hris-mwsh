import { describe, expect, it, vi } from "vitest";
import { guardSession } from "@/lib/session-guard.server";
import { SessionError } from "@/lib/session.server";

const setup = (resolve: () => Promise<{ id: string }>) => {
  const deps = { resolve: vi.fn(resolve), clearCookie: vi.fn(), setNoStore: vi.fn() };
  return deps;
};

const thrownResponse = async (promise: Promise<unknown>): Promise<Response> => {
  const error = await promise.catch((e: unknown) => e);
  expect(error).toBeInstanceOf(Response);
  return error as Response;
};

describe("guardSession (BR4, AC5, AC19; T21 findings 5 and 8)", () => {
  it("sets private, no-store before it resolves, so a success answer carries the header too", async () => {
    const order: string[] = [];
    const deps = {
      setNoStore: vi.fn(() => order.push("no-store")),
      resolve: vi.fn(async () => {
        order.push("resolve");
        return { id: "ctx" };
      }),
      clearCookie: vi.fn(),
    };
    await expect(guardSession(deps)).resolves.toEqual({ id: "ctx" });
    expect(order).toEqual(["no-store", "resolve"]);
    expect(deps.clearCookie).not.toHaveBeenCalled();
  });

  it("answers 401 and clears the cookie for no session or a rejected refresh", async () => {
    const deps = setup(async () => {
      throw new SessionError(401, "Sesi berakhir");
    });
    const response = await thrownResponse(guardSession(deps));
    expect(response.status).toBe(401);
    expect(response.headers.get("Cache-Control")).toBe("private, no-store");
    expect(deps.clearCookie).toHaveBeenCalledTimes(1);
    expect(await response.json()).toMatchObject({ code: "UNAUTHORIZED", message: "Sesi berakhir" });
  });

  it("answers 503 and keeps the cookie when the refresh lock stayed busy", async () => {
    const deps = setup(async () => {
      throw new SessionError(503, "Sesi sedang disegarkan, coba lagi");
    });
    const response = await thrownResponse(guardSession(deps));
    expect(response.status).toBe(503);
    expect(response.headers.get("Cache-Control")).toBe("private, no-store");
    expect(deps.clearCookie).not.toHaveBeenCalled();
    expect(await response.json()).toMatchObject({ code: "SESSION_BUSY" });
  });

  it("rethrows an error that is not a SessionError, and keeps the cookie", async () => {
    const boom = new Error("redis down");
    const deps = setup(async () => {
      throw boom;
    });
    await expect(guardSession(deps)).rejects.toBe(boom);
    expect(deps.clearCookie).not.toHaveBeenCalled();
  });
});
