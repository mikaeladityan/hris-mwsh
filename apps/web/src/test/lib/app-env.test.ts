import { describe, expect, it } from "vitest";
import { resolveAppEnv } from "@/lib/app-env";

describe("resolveAppEnv", () => {
    it("resolves staging with badge, title prefix, and staging favicon", () => {
        expect(resolveAppEnv({ VITE_APP_ENV: "staging", DEV: false })).toEqual({
            name: "staging",
            isProduction: false,
            badgeLabel: "Staging",
            titlePrefix: "[STAGING] ",
            faviconSvg: "/favicon-staging.svg",
        });
    });

    it("resolves development with title prefix and development favicon, without a badge", () => {
        expect(resolveAppEnv({ VITE_APP_ENV: "development", DEV: true })).toEqual({
            name: "development",
            isProduction: false,
            badgeLabel: null,
            titlePrefix: "[DEV] ",
            faviconSvg: "/favicon-development.svg",
        });
    });

    it("resolves production with no marker and default favicon", () => {
        expect(resolveAppEnv({ VITE_APP_ENV: "production", DEV: true })).toEqual({
            name: "production",
            isProduction: true,
            badgeLabel: null,
            titlePrefix: "",
            faviconSvg: "/favicon.svg",
        });
    });

    it("trims and lowercases VITE_APP_ENV", () => {
        expect(resolveAppEnv({ VITE_APP_ENV: "  STAGING  ", DEV: false }).name).toBe("staging");
        expect(resolveAppEnv({ VITE_APP_ENV: " Development ", DEV: false }).name).toBe("development");
    });

    it("defaults empty or blank env to development when DEV is true and production in builds", () => {
        expect(resolveAppEnv({ DEV: true }).name).toBe("development");
        expect(resolveAppEnv({ VITE_APP_ENV: "   ", DEV: true }).name).toBe("development");
        expect(resolveAppEnv({ DEV: false }).name).toBe("production");
        expect(resolveAppEnv({}).name).toBe("production");
        expect(resolveAppEnv({ VITE_APP_ENV: "   " }).name).toBe("production");
    });

    it("falls back to production for unknown values even when DEV is true", () => {
        expect(resolveAppEnv({ VITE_APP_ENV: "qa", DEV: true })).toEqual({
            name: "production",
            isProduction: true,
            badgeLabel: null,
            titlePrefix: "",
            faviconSvg: "/favicon.svg",
        });
    });

    it("returns a frozen object", () => {
        expect(Object.isFrozen(resolveAppEnv({ VITE_APP_ENV: "staging" }))).toBe(true);
    });
});
