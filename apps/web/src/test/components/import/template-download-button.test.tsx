/** @vitest-environment jsdom */
import { cleanup, render, screen } from "@testing-library/react";
import { afterEach, expect, it } from "vitest";
import { TemplateDownloadButton } from "@/components/import/template-download-button";

afterEach(cleanup);

it("is a download link to the BFF route with the default label (AC9)", () => {
    render(<TemplateDownloadButton href="/api/files/x-import-template" filename="templat-x.csv" />);
    const link = screen.getByRole("link", { name: "Unduh Templat CSV" });
    expect(link.getAttribute("href")).toBe("/api/files/x-import-template");
    expect(link.getAttribute("download")).toBe("templat-x.csv");
});

it("takes another label", () => {
    render(<TemplateDownloadButton href="/h" filename="f.csv" label="Unduh Templat Kalender" />);
    expect(screen.getByRole("link", { name: "Unduh Templat Kalender" })).toBeTruthy();
});

it("hides the icon from assistive technology", () => {
    render(<TemplateDownloadButton href="/h" filename="f.csv" />);
    expect(screen.getByRole("link").querySelector("svg")?.getAttribute("aria-hidden")).toBe("true");
});
