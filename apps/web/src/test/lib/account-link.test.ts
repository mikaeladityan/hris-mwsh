import { describe, expect, it } from "vitest";
import { buildAccountLinkText, mapBffData, toBulkLinks, toIssuedLink } from "@/lib/account-link";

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
