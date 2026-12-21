// @vitest-environment jsdom
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { ACT_AS_BLOCKED_MESSAGE, ApiClientError, apiFetch, apiFetchBlob, STALE_IDENTITY_MESSAGE } from "@/lib/api";
import { errorAtom } from "@/shared/store";
import { jotaiStore } from "@/lib/store";
import { registerAuthBridge } from "@/features/auth/auth.bridge";
import * as authService from "@/features/auth/auth.service";
import {
  accessTokenAtom,
  actAsGenerationAtom,
  actAsSessionAtom,
  actAsTokenAtom,
  beginActAsAtom,
  clearSessionAtom,
  endActAsAtom,
  currentUserAtom,
  setSessionAtom,
} from "@/features/auth/auth.store";
import type { AuthUser } from "@/features/auth/auth.schema";

const OWN_USER: AuthUser = {
  id: "own",
  email: "budi@example.test",
  status: "ACTIVE",
  role: "manager",
  permissions: [],
  profile: { first_name: "Budi", last_name: null, photo: null },
};

function jsonResponse(status: number, body: unknown): Response {
  return new Response(JSON.stringify(body), { status, headers: { "Content-Type": "application/json" } });
}

function authHeader(fetchMock: ReturnType<typeof vi.spyOn>, call: number): string | undefined {
  const init = fetchMock.mock.calls[call]?.[1] as RequestInit | undefined;
  return (init?.headers as Record<string, string> | undefined)?.Authorization;
}

function startActAs(token = "ACT-TOKEN"): void {
  jotaiStore.set(beginActAsAtom, {
    user: { ...OWN_USER, id: "t1", email: "sari@example.test", role: "staff" },
    token,
    session: {
      target: { id: "t1", email: "sari@example.test", name: "Sari" },
      started_at: new Date("2026-11-17T09:00:00.000Z"),
      expires_at: new Date("2026-11-17T10:00:00.000Z"),
    },
  });
}

beforeEach(() => {
  registerAuthBridge();
  jotaiStore.set(accessTokenAtom, "OWN-TOKEN");
  jotaiStore.set(currentUserAtom, OWN_USER);
});

afterEach(() => {
  jotaiStore.set(clearSessionAtom);
  vi.restoreAllMocks();
});

describe("apiFetch with an act-as token (DESIGN r1 F1)", () => {
  it("sends the act-as token instead of the own token", async () => {
    startActAs();
    const fetchMock = vi.spyOn(globalThis, "fetch").mockResolvedValue(jsonResponse(200, { status: "success", data: {} }));

    await apiFetch("/ping");

    expect(authHeader(fetchMock, 0)).toBe("Bearer ACT-TOKEN");
  });

  it("never refreshes and never retries a 401; it ends the act-as session and throws the original error", async () => {
    startActAs();
    const refresh = vi.spyOn(authService, "refresh");
    const fetchMock = respondByToken();

    const error = await apiFetch("/ping").catch((e: unknown) => e);

    expect(error).toBeInstanceOf(ApiClientError);
    expect((error as ApiClientError).status).toBe(401);
    expect((error as ApiClientError).message).toBe("Act-as ended");
    expect(refresh).not.toHaveBeenCalled();
    expect(sentWithActAsToken(fetchMock)).toBe(1);
    expect(jotaiStore.get(actAsTokenAtom)).toBeNull();
    expect(jotaiStore.get(actAsSessionAtom)).toBeNull();
    expect(jotaiStore.get(currentUserAtom)).toEqual(OWN_USER);
    expect(jotaiStore.get(accessTokenAtom)).toBe("OWN-TOKEN");
  });

  it("does not repeat a write under the own identity after a 401", async () => {
    startActAs();
    const fetchMock = respondByToken();

    await expect(apiFetch("/orders", { method: "POST", json: { qty: 1 } })).rejects.toBeInstanceOf(ApiClientError);

    // The write goes out once, with the act-as token; the only other call is the DELETE of the session.
    expect(sentWithActAsToken(fetchMock)).toBe(1);
    expect(fetchMock.mock.calls.filter(([, init]: [unknown, RequestInit | undefined]) => (init as RequestInit).method === "POST")).toHaveLength(1);
  });

  it("applies the same rule to apiFetchBlob", async () => {
    startActAs();
    const refresh = vi.spyOn(authService, "refresh");
    const fetchMock = respondByToken();

    await expect(apiFetchBlob("/export")).rejects.toBeInstanceOf(ApiClientError);

    expect(refresh).not.toHaveBeenCalled();
    expect(sentWithActAsToken(fetchMock)).toBe(1);
    expect(jotaiStore.get(actAsTokenAtom)).toBeNull();
  });

  it("keeps a non-401 error from ending the session", async () => {
    startActAs();
    vi.spyOn(globalThis, "fetch").mockResolvedValue(jsonResponse(403, { code: "ACT_AS_BLOCKED", message: "blocked" }));

    await expect(apiFetch("/me", { method: "PATCH", json: {} })).rejects.toBeInstanceOf(ApiClientError);

    expect(jotaiStore.get(actAsTokenAtom)).toBe("ACT-TOKEN");
  });
});

describe("apiFetch with the own token (no regression)", () => {
  it("still refreshes once and retries once on a 401", async () => {
    vi.spyOn(authService, "refresh").mockResolvedValue({
      accountId: "own",
      accessToken: "OWN-TOKEN-2",
      refreshToken: "r",
      accessTokenExpiresIn: 60,
      refreshTokenExpiresIn: 600,
    });
    const fetchMock = vi
      .spyOn(globalThis, "fetch")
      .mockResolvedValueOnce(jsonResponse(401, { message: "expired" }))
      .mockResolvedValueOnce(jsonResponse(200, { status: "success", data: { ok: 1 } }));

    const data = await apiFetch<{ ok: number }>("/ping");

    expect(data).toEqual({ ok: 1 });
    expect(fetchMock).toHaveBeenCalledTimes(2);
    expect(authHeader(fetchMock, 0)).toBe("Bearer OWN-TOKEN");
    expect(authHeader(fetchMock, 1)).toBe("Bearer OWN-TOKEN-2");
  });
});

describe("apiFetch with the opt-in identity guard", () => {
  it("keeps the standard refresh and retry while the identity is current", async () => {
    const refresh = vi.spyOn(authService, "refresh").mockResolvedValue({
      accountId: "own",
      accessToken: "OWN-TOKEN-2",
      refreshToken: "r",
      accessTokenExpiresIn: 60,
      refreshTokenExpiresIn: 600,
    });
    const fetchMock = vi
      .spyOn(globalThis, "fetch")
      .mockResolvedValueOnce(jsonResponse(401, { message: "expired" }))
      .mockResolvedValueOnce(jsonResponse(200, { status: "success", data: { ok: 1 } }));
    await expect(apiFetch("/ping", { isCurrent: () => true })).resolves.toEqual({ ok: 1 });
    expect(refresh).toHaveBeenCalledTimes(1);
    expect(fetchMock).toHaveBeenCalledTimes(2);
    expect((fetchMock.mock.calls[0]?.[1] as Record<string, unknown>).isCurrent).toBeUndefined();
  });

  it("does not refresh, replay or end the session on a 401 after the identity changed", async () => {
    const refresh = vi.spyOn(authService, "refresh");
    const fetchMock = vi.spyOn(globalThis, "fetch").mockResolvedValueOnce(jsonResponse(401, { message: "expired" }));
    await expect(apiFetch("/ping", { isCurrent: () => false })).rejects.toMatchObject({ status: 401 });
    expect(refresh).not.toHaveBeenCalled();
    expect(fetchMock).toHaveBeenCalledTimes(1);
    expect(jotaiStore.get(accessTokenAtom)).toBe("OWN-TOKEN");
  });

  it("does not replay with the new token when the identity changes during the refresh", async () => {
    let current = true;
    vi.spyOn(authService, "refresh").mockImplementation(async () => {
      current = false;
      return { accountId: "own", accessToken: "NEW", refreshToken: "r", accessTokenExpiresIn: 60, refreshTokenExpiresIn: 600 };
    });
    const fetchMock = vi.spyOn(globalThis, "fetch").mockResolvedValueOnce(jsonResponse(401, { message: "expired" }));
    await expect(apiFetch("/ping", { isCurrent: () => current })).rejects.toMatchObject({ status: 401 });
    expect(fetchMock).toHaveBeenCalledTimes(1);
  });

  it("does not end an act-as session for a 401 of a request that belongs to another identity", async () => {
    startActAs();
    const fetchMock = vi.spyOn(globalThis, "fetch").mockResolvedValueOnce(jsonResponse(401, { message: "expired" }));
    await expect(apiFetch("/ping", { isCurrent: () => false })).rejects.toMatchObject({ status: 401 });
    expect(fetchMock).toHaveBeenCalledTimes(1);
    expect(jotaiStore.get(actAsTokenAtom)).toBe("ACT-TOKEN");
  });
});

describe("the auth bridge applies refreshed tokens only to the session that asked", () => {
  const TOKENS = { accountId: "own", accessToken: "REFRESHED", refreshToken: "r", accessTokenExpiresIn: 60, refreshTokenExpiresIn: 600 };

  function pendingRefresh() {
    let resolve: (value: typeof TOKENS) => void = () => undefined;
    vi.spyOn(authService, "refresh").mockImplementation(() => new Promise((done) => { resolve = done; }));
    return { finish: () => resolve(TOKENS) };
  }

  it("applies the tokens when the session is unchanged (standard refresh)", async () => {
    const refresh = pendingRefresh();
    vi.spyOn(globalThis, "fetch")
      .mockResolvedValueOnce(jsonResponse(401, { message: "expired" }))
      .mockResolvedValueOnce(jsonResponse(200, { status: "success", data: { ok: 1 } }));
    const request = apiFetch<{ ok: number }>("/ping");
    await vi.waitFor(() => expect(authService.refresh).toHaveBeenCalledTimes(1));
    refresh.finish();
    await expect(request).resolves.toEqual({ ok: 1 });
    expect(jotaiStore.get(accessTokenAtom)).toBe("REFRESHED");
  });

  it("a session that was cleared while the refresh ran: the request fails with a 401 and nothing is applied", async () => {
    const refresh = pendingRefresh();
    const fetchMock = vi.spyOn(globalThis, "fetch").mockResolvedValue(jsonResponse(401, { message: "expired" }));
    const request = apiFetch("/ping").catch((error: unknown) => error);
    await vi.waitFor(() => expect(authService.refresh).toHaveBeenCalledTimes(1));
    jotaiStore.set(clearSessionAtom);
    refresh.finish();
    expect(await request).toMatchObject({ status: 401, message: STALE_IDENTITY_MESSAGE });
    expect(fetchMock).toHaveBeenCalledTimes(1);
    expect(jotaiStore.get(accessTokenAtom)).toBeNull();
  });

  it("a request of a new session waits for the previous refresh, then gets its own: exact token lifecycle, request headers and calls", async () => {
    const resolvers: Array<(tokens: typeof TOKENS) => void> = [];
    const refresh = vi.spyOn(authService, "refresh").mockImplementation(() => new Promise((done) => { resolvers.push(done); }));
    const fetchMock = vi.spyOn(globalThis, "fetch").mockImplementation(async (_url, init) => {
      const header = (init?.headers as Record<string, string> | undefined)?.Authorization;
      return header === "Bearer SESSION-B-REFRESHED" ? jsonResponse(200, { status: "success", data: { ok: "B" } }) : jsonResponse(401, { message: "expired" });
    });

    // Session A asks for a refresh; then the user signs out and a second session signs in.
    const first = apiFetch("/a").catch((error: unknown) => error);
    await vi.waitFor(() => expect(refresh).toHaveBeenCalledTimes(1));
    jotaiStore.set(clearSessionAtom);
    jotaiStore.set(accessTokenAtom, "SESSION-B");
    jotaiStore.set(currentUserAtom, OWN_USER);
    const second = apiFetch<{ ok: string }>("/b").catch((error: unknown) => error);
    await vi.waitFor(() => expect(fetchMock).toHaveBeenCalledTimes(2));
    // Refresh requests are serialized across sessions: B has not sent its own yet.
    expect(refresh).toHaveBeenCalledTimes(1);

    // A's refresh answers: its tokens are not applied, its request fails, the live session B is untouched.
    resolvers[0]?.({ ...TOKENS, accessToken: "PREVIOUS-SESSION" });
    expect(await first).toMatchObject({ status: 401, message: STALE_IDENTITY_MESSAGE });
    expect(jotaiStore.get(accessTokenAtom)).toBe("SESSION-B");

    // Now B's refresh runs, and its valid tokens are applied and used for the replay.
    await vi.waitFor(() => expect(refresh).toHaveBeenCalledTimes(2));
    resolvers[1]?.({ ...TOKENS, accessToken: "SESSION-B-REFRESHED" });
    expect(await second).toEqual({ ok: "B" });
    expect(jotaiStore.get(accessTokenAtom)).toBe("SESSION-B-REFRESHED");

    const headers = fetchMock.mock.calls.map(([url, init]) => [new URL(String(url), "http://_").pathname, (init?.headers as Record<string, string>).Authorization]);
    expect(headers).toEqual([
      ["/api/app/a", "Bearer OWN-TOKEN"],
      ["/api/app/b", "Bearer SESSION-B"],
      ["/api/app/b", "Bearer SESSION-B-REFRESHED"],
    ]);
  });

  it("an act-as session that started while the refresh ran: the request fails with a 401, nothing is applied and the active session stays", async () => {
    const refresh = pendingRefresh();
    const fetchMock = vi.spyOn(globalThis, "fetch").mockResolvedValue(jsonResponse(401, { message: "expired" }));
    const request = apiFetch("/ping").catch((error: unknown) => error);
    await vi.waitFor(() => expect(authService.refresh).toHaveBeenCalledTimes(1));
    startActAs();
    refresh.finish();
    const error = await request;
    expect(error).toBeInstanceOf(ApiClientError);
    expect(error).toMatchObject({ status: 401, message: STALE_IDENTITY_MESSAGE });
    // One request only: no replay with the act-as token, no session ended.
    expect(fetchMock).toHaveBeenCalledTimes(1);
    expect(jotaiStore.get(accessTokenAtom)).toBe("OWN-TOKEN");
    expect(jotaiStore.get(actAsTokenAtom)).toBe("ACT-TOKEN");
  });
});

describe("every bearer request is checked against the session that sent it", () => {
  const NEW_USER: AuthUser = { ...OWN_USER, id: "new", email: "new@example.test" };
  const NEW_TOKENS = { accessToken: "NEW-ACCOUNT-TOKEN", refreshToken: "r", accessTokenExpiresIn: 60, refreshTokenExpiresIn: 600 };

  /** One fetch the test answers by hand. */
  function heldFetch() {
    const answers: Array<(response: Response) => void> = [];
    const fetchMock = vi.spyOn(globalThis, "fetch").mockImplementation(() => new Promise<Response>((done) => { answers.push(done); }));
    return { answers, fetchMock };
  }

  it("a new login moves the session generation", () => {
    const before = jotaiStore.get(actAsGenerationAtom);
    jotaiStore.set(setSessionAtom, { user: NEW_USER, tokens: NEW_TOKENS });
    expect(jotaiStore.get(actAsGenerationAtom)).toBe(before + 1);
  });

  it("a success that arrives after a new login is dropped, not delivered to the caller, and the new session is untouched", async () => {
    const { answers, fetchMock } = heldFetch();
    const refresh = vi.spyOn(authService, "refresh");
    const request = apiFetch("/a").then(() => "delivered", (error: unknown) => error);
    await vi.waitFor(() => expect(answers).toHaveLength(1));
    jotaiStore.set(setSessionAtom, { user: NEW_USER, tokens: NEW_TOKENS });
    answers[0]?.(jsonResponse(200, { status: "success", data: { secret: "of the old account" } }));
    expect(await request).toMatchObject({ status: 401, message: STALE_IDENTITY_MESSAGE });
    expect(fetchMock).toHaveBeenCalledTimes(1);
    expect(refresh).not.toHaveBeenCalled();
    expect(jotaiStore.get(accessTokenAtom)).toBe("NEW-ACCOUNT-TOKEN");
    expect(jotaiStore.get(currentUserAtom)).toEqual(NEW_USER);
  });

  it("a 401 that arrives after a new login neither refreshes, nor replays as the new account, nor ends the new session", async () => {
    const { answers, fetchMock } = heldFetch();
    const refresh = vi.spyOn(authService, "refresh");
    const request = apiFetch("/a").catch((error: unknown) => error);
    await vi.waitFor(() => expect(answers).toHaveLength(1));
    jotaiStore.set(setSessionAtom, { user: NEW_USER, tokens: NEW_TOKENS });
    answers[0]?.(jsonResponse(401, { message: "expired" }));
    expect(await request).toMatchObject({ status: 401, message: STALE_IDENTITY_MESSAGE });
    expect(fetchMock).toHaveBeenCalledTimes(1);
    expect(refresh).not.toHaveBeenCalled();
    expect(jotaiStore.get(accessTokenAtom)).toBe("NEW-ACCOUNT-TOKEN");
  });

  it("a stale write is never repeated: one POST, no retry as another account", async () => {
    const { answers, fetchMock } = heldFetch();
    const refresh = vi.spyOn(authService, "refresh");
    const request = apiFetch("/orders", { method: "POST", json: { qty: 1 } }).catch((error: unknown) => error);
    await vi.waitFor(() => expect(answers).toHaveLength(1));
    jotaiStore.set(clearSessionAtom);
    jotaiStore.set(setSessionAtom, { user: NEW_USER, tokens: NEW_TOKENS });
    answers[0]?.(jsonResponse(401, { message: "expired" }));
    expect(await request).toMatchObject({ status: 401 });
    expect(fetchMock.mock.calls.filter(([, init]) => (init as RequestInit).method === "POST")).toHaveLength(1);
    expect(refresh).not.toHaveBeenCalled();
  });

  it("a request of a session that logged out is dropped when its answer arrives, whatever the answer", async () => {
    const { answers } = heldFetch();
    const request = apiFetch("/a").then(() => "delivered", (error: unknown) => error);
    await vi.waitFor(() => expect(answers).toHaveLength(1));
    jotaiStore.set(clearSessionAtom);
    answers[0]?.(jsonResponse(403, { message: "Account is not active" }));
    // The inactive-account handler of an old session must not run: the answer is stale before it is handled.
    expect(await request).toMatchObject({ status: 401, message: STALE_IDENTITY_MESSAGE });
  });

  it("an act-as session that starts while an own request runs drops that answer and keeps the act-as session", async () => {
    const { answers } = heldFetch();
    const request = apiFetch("/a").then(() => "delivered", (error: unknown) => error);
    await vi.waitFor(() => expect(answers).toHaveLength(1));
    startActAs();
    answers[0]?.(jsonResponse(200, { status: "success", data: {} }));
    expect(await request).toMatchObject({ status: 401, message: STALE_IDENTITY_MESSAGE });
    expect(jotaiStore.get(actAsTokenAtom)).toBe("ACT-TOKEN");
  });

  /** A response whose headers have arrived but whose body the test releases by hand. */
  function slowBody(status: number) {
    let finish: (body: unknown) => void = () => undefined;
    let markStarted: () => void = () => undefined;
    const body = new Promise<unknown>((done) => { finish = done; });
    // `started` resolves when the transport begins to read the body (json() or blob() is called), so a test can change the
    // session during the read, not before it starts.
    const started = new Promise<void>((done) => { markStarted = done; });
    const response = {
      status,
      ok: status >= 200 && status < 300,
      json: () => { markStarted(); return body; },
      blob: () => { markStarted(); return body.then(() => new Blob(["x"])); },
    } as unknown as Response;
    return { response, finish, started };
  }

  it("a JSON body that finishes after a new login is dropped before it is delivered", async () => {
    const { response, finish, started } = slowBody(200);
    vi.spyOn(globalThis, "fetch").mockResolvedValue(response);
    const request = apiFetch("/a").then(() => "delivered", (error: unknown) => error);
    // The session changes while the body is being read, not before the read starts.
    await started;
    jotaiStore.set(setSessionAtom, { user: NEW_USER, tokens: NEW_TOKENS });
    finish({ status: "success", data: { secret: "of the old account" } });
    expect(await request).toMatchObject({ status: 401, message: STALE_IDENTITY_MESSAGE });
    expect(jotaiStore.get(currentUserAtom)).toEqual(NEW_USER);
  });

  it("an account-inactive error body that finishes after a new login does not clear or redirect the new session", async () => {
    const { response, finish, started } = slowBody(403);
    vi.spyOn(globalThis, "fetch").mockResolvedValue(response);
    const assign = vi.fn();
    vi.stubGlobal("location", { ...window.location, assign });
    const request = apiFetch("/a").catch((error: unknown) => error);
    // The session changes while the body is being read, not before the read starts.
    await started;
    jotaiStore.set(setSessionAtom, { user: NEW_USER, tokens: NEW_TOKENS });
    finish({ message: "Account is not active" });
    expect(await request).toMatchObject({ status: 401, message: STALE_IDENTITY_MESSAGE });
    expect(assign).not.toHaveBeenCalled();
    expect(jotaiStore.get(accessTokenAtom)).toBe("NEW-ACCOUNT-TOKEN");
    expect(jotaiStore.get(currentUserAtom)).toEqual(NEW_USER);
    vi.unstubAllGlobals();
  });

  it("the same inactive-account answer of the live session still clears it and redirects", async () => {
    const { response, finish, started } = slowBody(403);
    vi.spyOn(globalThis, "fetch").mockResolvedValue(response);
    const assign = vi.fn();
    vi.stubGlobal("location", { ...window.location, assign });
    const request = apiFetch("/a").catch((error: unknown) => error);
    // The session changes while the body is being read, not before the read starts.
    await started;
    finish({ message: "Account is not active" });
    expect(await request).toMatchObject({ status: 403 });
    expect(assign).toHaveBeenCalledWith("/login?notice=inactive");
    vi.unstubAllGlobals();
  });

  it("a blob body that finishes after the session was replaced is dropped", async () => {
    const { response, finish, started } = slowBody(200);
    vi.spyOn(globalThis, "fetch").mockResolvedValue(response);
    const request = apiFetchBlob("/export.csv").then(() => "delivered", (error: unknown) => error);
    // The session changes while the body is being read, not before the read starts.
    await started;
    jotaiStore.set(clearSessionAtom);
    finish("csv");
    expect(await request).toMatchObject({ status: 401, message: STALE_IDENTITY_MESSAGE });
  });

  it("a blob error body that finishes after the session was replaced does not run the error handlers", async () => {
    const { response, finish, started } = slowBody(403);
    vi.spyOn(globalThis, "fetch").mockResolvedValue(response);
    const assign = vi.fn();
    vi.stubGlobal("location", { ...window.location, assign });
    const request = apiFetchBlob("/export.csv").catch((error: unknown) => error);
    // The session changes while the body is being read, not before the read starts.
    await started;
    jotaiStore.set(setSessionAtom, { user: NEW_USER, tokens: NEW_TOKENS });
    finish({ message: "Account is not active" });
    expect(await request).toMatchObject({ status: 401, message: STALE_IDENTITY_MESSAGE });
    expect(assign).not.toHaveBeenCalled();
    vi.unstubAllGlobals();
  });

  it("a current login keeps working after a stale request: its own 401 refreshes once and replays with the refreshed token", async () => {
    jotaiStore.set(setSessionAtom, { user: NEW_USER, tokens: NEW_TOKENS });
    vi.spyOn(authService, "refresh").mockResolvedValue({ ...NEW_TOKENS, accountId: "new", accessToken: "NEW-ACCOUNT-REFRESHED" });
    const fetchMock = vi.spyOn(globalThis, "fetch").mockImplementation(async (_url, init) => {
      const header = (init?.headers as Record<string, string> | undefined)?.Authorization;
      return header === "Bearer NEW-ACCOUNT-REFRESHED" ? jsonResponse(200, { status: "success", data: { ok: "new" } }) : jsonResponse(401, { message: "expired" });
    });
    await expect(apiFetch("/b")).resolves.toEqual({ ok: "new" });
    expect(jotaiStore.get(accessTokenAtom)).toBe("NEW-ACCOUNT-REFRESHED");
    expect(fetchMock.mock.calls.map(([, init]) => (init?.headers as Record<string, string>).Authorization)).toEqual([
      "Bearer NEW-ACCOUNT-TOKEN",
      "Bearer NEW-ACCOUNT-REFRESHED",
    ]);
  });
});

describe("apiFetch with a 403 ACT_AS_BLOCKED (BR7, BR8)", () => {
  const blocked = () => jsonResponse(403, { success: false, code: "ACT_AS_BLOCKED", message: "Action blocked during act-as" });

  it("shows the Indonesian toast, keeps the session, and throws the 403", async () => {
    startActAs();
    jotaiStore.set(errorAtom, { message: "" });
    vi.spyOn(globalThis, "fetch").mockResolvedValue(blocked());

    const error = await apiFetch("/purchase/po/x/approve", { method: "POST" }).catch((e: unknown) => e);

    expect(error).toBeInstanceOf(ApiClientError);
    expect((error as ApiClientError).status).toBe(403);
    expect((error as ApiClientError).message).toBe(ACT_AS_BLOCKED_MESSAGE);
    expect(ACT_AS_BLOCKED_MESSAGE).toBe("Aksi ini tidak tersedia saat act-as");
    expect(jotaiStore.get(errorAtom).message).toBe(ACT_AS_BLOCKED_MESSAGE);
    expect(jotaiStore.get(actAsTokenAtom)).toBe("ACT-TOKEN");
  });

  it("applies the same rule to apiFetchBlob", async () => {
    startActAs();
    jotaiStore.set(errorAtom, { message: "" });
    vi.spyOn(globalThis, "fetch").mockResolvedValue(blocked());

    await expect(apiFetchBlob("/export")).rejects.toMatchObject({ message: ACT_AS_BLOCKED_MESSAGE });

    expect(jotaiStore.get(errorAtom).message).toBe(ACT_AS_BLOCKED_MESSAGE);
  });

  it("leaves another 403 untouched", async () => {
    startActAs();
    jotaiStore.set(errorAtom, { message: "" });
    vi.spyOn(globalThis, "fetch").mockResolvedValue(jsonResponse(403, { success: false, code: "FORBIDDEN", message: "Permission required: po:read" }));

    await expect(apiFetch("/po")).rejects.toMatchObject({ message: "Permission required: po:read" });

    expect(jotaiStore.get(errorAtom).message).toBe("");
  });
});

describe("a late 401 of an ended act-as session (F2)", () => {
  it("does not end a newer session: start A, end A, start B, late 401 of A, B stays", async () => {
    startActAs("ACT-TOKEN-A");
    let resolveA: (res: Response) => void = () => {};
    vi.spyOn(globalThis, "fetch").mockImplementationOnce(() => new Promise<Response>((resolve) => { resolveA = resolve; }));

    const pending = apiFetch("/slow").catch((e: unknown) => e);
    jotaiStore.set(endActAsAtom);
    startActAs("ACT-TOKEN-B");
    resolveA(jsonResponse(401, { message: "Act-as ended" }));

    expect(await pending).toBeInstanceOf(ApiClientError);
    expect(jotaiStore.get(actAsTokenAtom)).toBe("ACT-TOKEN-B");
    expect(jotaiStore.get(actAsSessionAtom)).not.toBeNull();
  });
});

// Requests (not the end call) that went out with the act-as token.
function sentWithActAsToken(fetchMock: ReturnType<typeof vi.spyOn>): number {
  return fetchMock.mock.calls.filter(
    ([, init]: [unknown, RequestInit | undefined]) =>
      (init as RequestInit).method !== "DELETE" && ((init as RequestInit).headers as Record<string, string>).Authorization === "Bearer ACT-TOKEN",
  ).length;
}

// A request with the act-as token gets 401; the end call (DELETE) and any other token get 200.
function respondByToken(): ReturnType<typeof vi.spyOn> {
  return vi.spyOn(globalThis, "fetch").mockImplementation(async (_url, init) => {
    const header = ((init as RequestInit).headers as Record<string, string>).Authorization;
    return header === "Bearer ACT-TOKEN" && (init as RequestInit).method !== "DELETE"
      ? jsonResponse(401, { success: false, code: "ACT_AS_ENDED", message: "Act-as ended" })
      : jsonResponse(200, { status: "success", data: { ended: false } });
  });
}

describe("a 401 of an act-as token ends the server session too (CODE branch r1 A)", () => {
  it("clears the act-as state, then sends exactly one DELETE /me/act-as/session with the act-as token of the ended session", async () => {
    startActAs();
    const refresh = vi.spyOn(authService, "refresh");
    const fetchMock = respondByToken();

    await expect(apiFetch("/ping")).rejects.toBeInstanceOf(ApiClientError);

    await vi.waitFor(() => expect(fetchMock).toHaveBeenCalledTimes(2));
    const [first, second] = fetchMock.mock.calls as [[string, RequestInit], [string, RequestInit]];
    expect(authHeader(fetchMock, 0)).toBe("Bearer ACT-TOKEN");
    expect(second[0]).toContain("/me/act-as/session");
    expect(second[1].method).toBe("DELETE");
    expect(authHeader(fetchMock, 1)).toBe("Bearer ACT-TOKEN");
    expect(first[0]).toContain("/ping");
    expect(jotaiStore.get(actAsTokenAtom)).toBeNull();
    expect(refresh).not.toHaveBeenCalled();
  });

  it("ignores an error of the end call and never repeats it", async () => {
    startActAs();
    const fetchMock = vi.spyOn(globalThis, "fetch").mockImplementation(async (_url, init) => {
      return (init as RequestInit).method === "DELETE" ? jsonResponse(500, { message: "boom" }) : jsonResponse(401, { message: "Act-as ended" });
    });

    await expect(apiFetch("/ping")).rejects.toMatchObject({ status: 401 });

    await vi.waitFor(() => expect(fetchMock).toHaveBeenCalledTimes(2));
    await new Promise((resolve) => setTimeout(resolve, 20));
    expect(fetchMock).toHaveBeenCalledTimes(2);
  });

  it("sends no DELETE for a late 401 of an older token (F2)", async () => {
    startActAs("ACT-TOKEN-A");
    let resolveA: (res: Response) => void = () => {};
    const fetchMock = vi.spyOn(globalThis, "fetch").mockImplementationOnce(() => new Promise<Response>((resolve) => { resolveA = resolve; }));

    const pending = apiFetch("/slow").catch((e: unknown) => e);
    jotaiStore.set(endActAsAtom);
    startActAs("ACT-TOKEN-B");
    resolveA(jsonResponse(401, { message: "Act-as ended" }));
    await pending;
    await new Promise((resolve) => setTimeout(resolve, 20));

    expect(fetchMock).toHaveBeenCalledTimes(1);
    expect(jotaiStore.get(actAsTokenAtom)).toBe("ACT-TOKEN-B");
  });
});

describe("two tabs: the end call carries the token of the session it ends (CODE branch r2 F1)", () => {
  it("tab A holds session A, session B replaced it on the server, tab A gets a 401: DELETE goes out with token A, not the own token", async () => {
    startActAs("ACT-TOKEN-A");
    const fetchMock = vi.spyOn(globalThis, "fetch").mockImplementation(async (_url, init) =>
      (init as RequestInit).method === "DELETE"
        ? jsonResponse(200, { status: "success", data: { ended: false } })
        : jsonResponse(401, { success: false, code: "ACT_AS_ENDED", message: "Act-as ended" }),
    );

    await expect(apiFetch("/ping")).rejects.toMatchObject({ status: 401 });

    await vi.waitFor(() => expect(fetchMock).toHaveBeenCalledTimes(2));
    expect(authHeader(fetchMock, 1)).toBe("Bearer ACT-TOKEN-A");
    expect(authHeader(fetchMock, 1)).not.toBe("Bearer OWN-TOKEN");
  });

  it("a call with an explicit Authorization header never refreshes and never retries on a 401", async () => {
    const refresh = vi.spyOn(authService, "refresh");
    const fetchMock = vi.spyOn(globalThis, "fetch").mockResolvedValue(jsonResponse(401, { message: "Act-as ended" }));

    await expect(
      apiFetch("/me/act-as/session", { method: "DELETE", headers: { Authorization: "Bearer ACT-TOKEN-A" } }),
    ).rejects.toMatchObject({ status: 401 });

    expect(refresh).not.toHaveBeenCalled();
    expect(fetchMock).toHaveBeenCalledTimes(1);
    expect(authHeader(fetchMock, 0)).toBe("Bearer ACT-TOKEN-A");
  });
});

describe("an explicit Authorization header in any form (CODE branch r3 F1)", () => {
  const forms: Array<[string, () => RequestInit["headers"]]> = [
    ["a plain object with a lowercase key", () => ({ authorization: "Bearer ACT-TOKEN-A" })],
    ["a Headers object", () => new Headers({ authorization: "Bearer ACT-TOKEN-A" })],
    ["an array of pairs", () => [["authorization", "Bearer ACT-TOKEN-A"]]],
    ["a plain object with the canonical key", () => ({ Authorization: "Bearer ACT-TOKEN-A" })],
  ];

  it.each(forms)("%s: sends the explicit token, and a 401 neither refreshes, retries, nor ends the act-as session", async (_name, headers) => {
    startActAs("ACT-TOKEN-B");
    const refresh = vi.spyOn(authService, "refresh");
    const fetchMock = vi.spyOn(globalThis, "fetch").mockResolvedValue(jsonResponse(401, { message: "Act-as ended" }));

    await expect(apiFetch("/me/act-as/session", { method: "DELETE", headers: headers() })).rejects.toMatchObject({ status: 401 });

    expect(fetchMock).toHaveBeenCalledTimes(1);
    expect(refresh).not.toHaveBeenCalled();
    // Exactly one Authorization value reaches fetch, and it is the explicit one (not the session's token B).
    const sent = (fetchMock.mock.calls[0][1] as RequestInit).headers as Record<string, string>;
    const authKeys = Object.keys(sent).filter((key) => key.toLowerCase() === "authorization");
    expect(authKeys).toHaveLength(1);
    expect(sent[authKeys[0]]).toBe("Bearer ACT-TOKEN-A");
    expect(jotaiStore.get(actAsTokenAtom)).toBe("ACT-TOKEN-B");
  });
});

describe("the bridge ends the server session through the auth service (FA02)", () => {
  it("a 401 of the current act-as token calls endActAsSession with that token once", async () => {
    startActAs("ACT-TOKEN-A");
    const end = vi.spyOn(authService, "endActAsSession").mockResolvedValue({ ended: true });
    vi.spyOn(globalThis, "fetch").mockResolvedValue(jsonResponse(401, { message: "Act-as ended" }));

    await expect(apiFetch("/ping")).rejects.toMatchObject({ status: 401 });

    expect(end.mock.calls).toEqual([["ACT-TOKEN-A"]]);
  });

  it("ignores an error of the end call", async () => {
    startActAs("ACT-TOKEN-A");
    const end = vi.spyOn(authService, "endActAsSession").mockRejectedValue(new Error("offline"));
    vi.spyOn(globalThis, "fetch").mockResolvedValue(jsonResponse(401, { message: "Act-as ended" }));

    await expect(apiFetch("/ping")).rejects.toMatchObject({ status: 401 });

    expect(end).toHaveBeenCalledTimes(1);
    expect(jotaiStore.get(actAsTokenAtom)).toBeNull();
  });

  it("a late 401 of an older token calls nothing", async () => {
    startActAs("ACT-TOKEN-A");
    const end = vi.spyOn(authService, "endActAsSession").mockResolvedValue({ ended: true });
    let resolveA: (res: Response) => void = () => {};
    vi.spyOn(globalThis, "fetch").mockImplementationOnce(() => new Promise<Response>((resolve) => { resolveA = resolve; }));

    const pending = apiFetch("/slow").catch((e: unknown) => e);
    jotaiStore.set(endActAsAtom);
    startActAs("ACT-TOKEN-B");
    resolveA(jsonResponse(401, { message: "Act-as ended" }));
    await pending;

    expect(end).not.toHaveBeenCalled();
    expect(jotaiStore.get(actAsTokenAtom)).toBe("ACT-TOKEN-B");
  });
});
