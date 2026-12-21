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

// ── Server-only values (ADR 0033 §8). No `VITE_` prefix: they never reach the browser bundle (FS05). ──

export type ServerEnv = Readonly<{
    /** Origin of the Go API, for example `http://127.0.0.1:8080`. */
    apiUrl: string;
    /** Shared secret that the API checks on every call from the BFF (BR3). */
    bffSecret: string;
    redisUrl: string;
    /** Public origin of this web app. The CSRF check compares `Origin` with it (BR5). */
    appOrigin: string;
    /** True when a trusted reverse proxy sets `X-Forwarded-For` (ADR 0033 §8). */
    trustedProxy: boolean;
}>;

const MIN_BFF_SECRET_LENGTH = 32;

function requireValue(env: Record<string, string | undefined>, name: string): string {
    const value = env[name]?.trim();
    if (!value) throw new Error(`Missing server env ${name}`);
    return value;
}

function requireOrigin(env: Record<string, string | undefined>, name: string): string {
    const value = requireValue(env, name);
    let url: URL;
    try {
        url = new URL(value);
    } catch {
        throw new Error(`Invalid server env ${name}: it must be an absolute http(s) URL`);
    }
    if (url.protocol !== "http:" && url.protocol !== "https:") {
        throw new Error(`Invalid server env ${name}: it must be an absolute http(s) URL`);
    }
    // A path, a query, or a fragment means a wrong setting: refuse it at start, never match a wrong origin later.
    if (url.pathname !== "/" || url.search !== "" || url.hash !== "" || url.username !== "" || url.password !== "") {
        throw new Error(`Invalid server env ${name}: use an origin only, without a path, a query, or credentials`);
    }
    // `URL.origin` lowercases the host and drops a default port, as the `Origin` header of a browser has it.
    return url.origin;
}

/** Read and check the server env. A message names the variable and never prints a value. */
export function readServerEnv(env: Record<string, string | undefined>): ServerEnv {
    const bffSecret = requireValue(env, "BFF_SECRET");
    if (bffSecret.length < MIN_BFF_SECRET_LENGTH) {
        throw new Error(`Invalid server env BFF_SECRET: use at least ${MIN_BFF_SECRET_LENGTH} characters`);
    }
    return {
        apiUrl: requireOrigin(env, "API_URL"),
        bffSecret,
        redisUrl: requireValue(env, "REDIS_URL"),
        appOrigin: requireOrigin(env, "APP_ORIGIN"),
        trustedProxy: env.TRUSTED_PROXY?.trim().toLowerCase() === "true",
    };
}
