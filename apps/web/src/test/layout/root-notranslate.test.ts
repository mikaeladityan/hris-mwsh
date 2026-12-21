import { readFileSync } from "node:fs";
import { resolve } from "node:path";
import { describe, expect, it } from "vitest";
import { Route } from "@/app/__root";

// Browser translation replaces the text nodes that React owns. A later React update then
// fails with "Failed to execute 'removeChild' on 'Node'" and the screen goes blank.
// This is a markup guard only. jsdom has no translator that honors `translate="no"`, so the
// crash itself is reproduced in the browser (Playwright repro in
// docs/plans/2026-11-28-html-notranslate.md). This test keeps the markers from being removed.
describe("root document blocks browser translation", () => {
    const source = readFileSync(resolve(__dirname, "../../app/__root.tsx"), "utf8");
    const htmlTag = source.match(/<html\b[^>]*>/)?.[0] ?? "";

    it("declares the Indonesian UI language on <html>", () => {
        expect(htmlTag).toContain('lang="id"');
    });

    it("marks <html> as not translatable", () => {
        expect(htmlTag).toContain('translate="no"');
    });

    it("adds the google notranslate meta tag", () => {
        const head = Route.options.head?.({} as never);
        const meta = (head && "meta" in head ? head.meta : []) ?? [];
        expect(meta).toContainEqual({ name: "google", content: "notranslate" });
    });
});
