import { describe, expect, it, vi } from "vitest";
import {
  buildAccountLinkText,
  issueOnce,
  mapBffData,
  oneShot,
  tokenFreeIssue,
  toBulkLinks,
  toIssuedLink,
  type AccountLinkIssued,
  type AccountLinkIssueVariables,
} from "@/lib/account-link";

const ISSUED: AccountLinkIssued = { link: "https://hris.example/aktivasi#t=" + "B".repeat(43), purpose: "ACTIVATE", expires_at: "2026-12-31T03:00:00Z", whatsapp_number: null };

describe("issueOnce and tokenFreeIssue (AA-BR13)", () => {
  it("gives the link to the caller as soon as it arrives, before the mutation ends (a slow onSuccess)", async () => {
    let endMutation: () => void = () => undefined;
    const mutateAsync = (variables: AccountLinkIssueVariables<object>) => {
      variables.keep(ISSUED);
      return new Promise<void>((resolve) => (endMutation = resolve));
    };
    await expect(issueOnce(mutateAsync, {})).resolves.toEqual(ISSUED);
    endMutation();
  });

  it("still gives the link when the mutation fails after the hand-off", async () => {
    const mutateAsync = async (variables: AccountLinkIssueVariables<object>) => {
      variables.keep(ISSUED);
      throw new Error("onSuccess failed");
    };
    await expect(issueOnce(mutateAsync, {})).resolves.toEqual(ISSUED);
  });

  it("rejects with the error when the mutation fails before the hand-off", async () => {
    const failure = new Error("refused");
    await expect(issueOnce(async () => Promise.reject(failure), {})).rejects.toBe(failure);
  });

  it("rejects when the mutation ends with no link", async () => {
    await expect(issueOnce(async () => undefined, {})).rejects.toThrow("no link");
  });

  it("oneShot gives the receiver the first value only, and drops the receiver at the first call", () => {
    const receive = vi.fn();
    const once = oneShot(receive);
    once(ISSUED);
    once({ ...ISSUED, link: "other" });
    expect(receive).toHaveBeenCalledTimes(1);
    expect(receive).toHaveBeenCalledWith(ISSUED);
  });

  it("keep of issueOnce stays quiet after the first call and after a failure", async () => {
    let again: (issued: AccountLinkIssued) => void = () => undefined;
    const mutateAsync = async (variables: AccountLinkIssueVariables<object>) => {
      variables.keep(ISSUED);
      again = variables.keep;
    };
    const first = await issueOnce(mutateAsync, {});
    expect(() => again({ ...ISSUED, link: "other" })).not.toThrow();
    expect(first).toEqual(ISSUED);
  });

  it("tokenFreeIssue returns the answer without the link and hands the link to keep", async () => {
    let kept: AccountLinkIssued | undefined;
    const answer = await tokenFreeIssue(async () => ISSUED)({ body: {}, keep: (issued) => (kept = issued) });
    expect(kept).toEqual(ISSUED);
    expect("link" in answer).toBe(false);
    expect(JSON.stringify(answer)).not.toContain("#t=");
  });
});

const TOKEN = "A".repeat(43);

describe("buildAccountLinkText (AA-BR13, aa open point)", () => {
  it("puts the token in the fragment and never in the path or the query", () => {
    const text = buildAccountLinkText("https://hris.example", TOKEN);
    expect(text).toBe(`https://hris.example/aktivasi#t=${TOKEN}`);
    const url = new URL(text);
    expect(url.pathname).toBe("/aktivasi");
    expect(url.search).toBe("");
    expect(url.hash).toBe(`#t=${TOKEN}`);
  });

  it("builds the dev link from the dev origin", () => {
    expect(buildAccountLinkText("http://localhost:3001", TOKEN)).toBe(`http://localhost:3001/aktivasi#t=${TOKEN}`);
  });
});

describe("mapBffData", () => {
  it("maps a success and passes a failure through unchanged", () => {
    expect(mapBffData({ ok: true, data: 2 }, (n) => n * 2)).toEqual({ ok: true, data: 4 });
    const failure = { ok: false, status: 409, message: "x", body: { code: "LINK_CHANGED" } } as const;
    expect(mapBffData(failure, () => 1)).toBe(failure);
  });
});

describe("toIssuedLink", () => {
  it("returns the link text and drops the raw token from the browser answer", () => {
    const issued = toIssuedLink("https://hris.example", {
      token: TOKEN,
      purpose: "ACTIVATE",
      expires_at: "2026-12-31T03:00:00Z",
      whatsapp_number: "628123456789",
    });
    expect(issued).toEqual({
      link: `https://hris.example/aktivasi#t=${TOKEN}`,
      purpose: "ACTIVATE",
      expires_at: "2026-12-31T03:00:00Z",
      whatsapp_number: "628123456789",
    });
    expect("token" in issued).toBe(false);
  });
});

describe("toBulkLinks", () => {
  const base = { employee_number: "E1", full_name: "Budi", division_name: "HR", phone: "0812" };

  it("adds a link to a CREATED item, drops its token, and keeps the order and counts", () => {
    const result = toBulkLinks("https://hris.example", {
      counts: { selected: 2, created: 1, skipped: 1, failed: 0 },
      items: [
        { ...base, employee_id: "a", result: "CREATED", skip_reason: null, token: TOKEN, purpose: "RESET", expires_at: "2026-12-24T04:00:00Z", whatsapp_number: null },
        { ...base, employee_id: "b", result: "SKIPPED", skip_reason: "LINK_LIVE" },
      ],
    });
    expect(result.counts).toEqual({ selected: 2, created: 1, skipped: 1, failed: 0 });
    expect(result.items.map((item) => item.employee_id)).toEqual(["a", "b"]);
    expect(result.items[0]).toMatchObject({ link: `https://hris.example/aktivasi#t=${TOKEN}`, purpose: "RESET" });
    expect(result.items[0] && "token" in result.items[0]).toBe(false);
    expect(result.items[1] && "link" in result.items[1]).toBe(false);
  });
});
