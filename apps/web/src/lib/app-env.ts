// Build-time environment marker (`VITE_APP_ENV`) so staging and local dev stay
// distinguishable from production in browser tabs and the topbar.

export type AppEnvName = "production" | "staging" | "development";

export type AppEnv = Readonly<{
    name: AppEnvName;
    isProduction: boolean;
    badgeLabel: string | null;
    titlePrefix: string;
    faviconSvg: string;
}>;

type AppEnvInput = {
    VITE_APP_ENV?: string;
    DEV?: boolean;
};

const APP_ENV_MAP: Record<AppEnvName, AppEnv> = {
    production: Object.freeze({
        name: "production",
        isProduction: true,
        badgeLabel: null,
        titlePrefix: "",
        faviconSvg: "/favicon.svg",
    }),
    staging: Object.freeze({
        name: "staging",
        isProduction: false,
        badgeLabel: "Staging",
        titlePrefix: "[STAGING] ",
        faviconSvg: "/favicon-staging.svg",
    }),
    development: Object.freeze({
        name: "development",
        isProduction: false,
        badgeLabel: null,
        titlePrefix: "[DEV] ",
        faviconSvg: "/favicon-development.svg",
    }),
};

/** Resolve `VITE_APP_ENV` (`production | staging | development`); empty defaults to `development` in dev and `production` in builds. */
export function resolveAppEnv(env: AppEnvInput): AppEnv {
    const raw = env.VITE_APP_ENV?.trim().toLowerCase();
    if (!raw) {
        return env.DEV === true ? APP_ENV_MAP.development : APP_ENV_MAP.production;
    }
    if (raw === "staging" || raw === "development" || raw === "production") {
        return APP_ENV_MAP[raw];
    }
    return APP_ENV_MAP.production;
}

export const appEnv: AppEnv = resolveAppEnv(import.meta.env);
