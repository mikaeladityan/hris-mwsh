// @vitest-environment jsdom
import { describe, test, expect } from "vitest";
import { render } from "@testing-library/react";
import { PageTitleProvider, usePageTitle } from "@/components/providers/page-title";
import { appEnv } from "@/lib/app-env";
import { brand } from "@/lib/brand";

function Page({ title }: { title: string }) {
    usePageTitle(title);
    return null;
}

describe("page title format (AC22)", () => {
    test("AC22: a page title sets the browser title to Brand — page title", () => {
        render(<PageTitleProvider><Page title="PO Tracking" /></PageTitleProvider>);
        expect(document.title).toBe(`${appEnv.titlePrefix}${brand.name} — PO Tracking`);
    });

    test("AC22: the Dashboard keeps its browser title Brand — Dashboard", () => {
        render(<PageTitleProvider><Page title="Dashboard" /></PageTitleProvider>);
        expect(document.title).toBe(`${appEnv.titlePrefix}${brand.name} — Dashboard`);
    });
});
