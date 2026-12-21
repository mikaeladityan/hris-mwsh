import { describe, expect, it } from "vitest";
import { clampZoom, fitZoom, stepZoom, ZOOM_MAX, ZOOM_MIN, zoomLabel } from "@/features/rbac/division/chart-zoom";

describe("chart zoom", () => {
    it("steps by 10 percent and stays inside the limits", () => {
        expect(stepZoom(1, 1)).toBe(1.1);
        expect(stepZoom(1, -1)).toBe(0.9);
        expect(stepZoom(ZOOM_MAX, 1)).toBe(ZOOM_MAX);
        expect(stepZoom(ZOOM_MIN, -1)).toBe(ZOOM_MIN);
        expect(stepZoom(0.7000000001, 1)).toBe(0.8);
    });

    it("clamps any value", () => {
        expect(clampZoom(0.1)).toBe(ZOOM_MIN);
        expect(clampZoom(3)).toBe(ZOOM_MAX);
        expect(clampZoom(0.456)).toBe(0.46);
    });

    it("fits the content inside the viewport, never above 100 percent", () => {
        expect(fitZoom({ viewportWidth: 800, viewportHeight: 600, contentWidth: 1600, contentHeight: 600 })).toBe(0.5);
        expect(fitZoom({ viewportWidth: 912, viewportHeight: 2000, contentWidth: 2000, contentHeight: 600 })).toBe(0.45);
        expect(fitZoom({ viewportWidth: 1000, viewportHeight: 800, contentWidth: 500, contentHeight: 400 })).toBe(1);
        expect(fitZoom({ viewportWidth: 300, viewportHeight: 300, contentWidth: 3000, contentHeight: 3000 })).toBe(ZOOM_MIN);
        expect(fitZoom({ viewportWidth: 300, viewportHeight: 300, contentWidth: 0, contentHeight: 0 })).toBe(1);
    });

    it("formats a percent label", () => {
        expect(zoomLabel(0.9)).toBe("90%");
        expect(zoomLabel(1.1)).toBe("110%");
    });
});
