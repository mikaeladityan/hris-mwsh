import { cleanEnv, str, port, url, num, makeValidator } from "envalid";

// A whole number of at least 1, for retention windows that must never purge fresh data.
const positiveInt = makeValidator<number>((input) => {
    const value = Number(input);
    if (!Number.isInteger(value) || value < 1) throw new Error("must be a whole number of at least 1");
    return value;
});

const _env = cleanEnv(process.env, {
    NODE_ENV: str({ choices: ["development", "test", "production"], default: "development" }),
    APP_NAME: str({ default: "HRIS" }),
    BASE_URL: url({ default: "http://localhost" }),
    PORT: port({ default: 3000 }),
    HOSTNAME: str({ default: "localhost" }),
    COOKIE_DOMAIN: str({ default: "" }),

    // Database
    DATABASE_URL: url(),

    // Log
    LOG_LEVEL: str({
        choices: ["error", "warn", "info", "http", "verbose", "debug", "silly"],
        default: "info",
    }),

    // Redis
    REDIS_HOST: str({ default: "127.0.0.1" }),
    REDIS_PORT: port({ default: 6379 }),
    REDIS_PASSWORD: str({ default: "" }),
    REDIS_DB: num({ default: 0 }),

    // Auth
    PASETO_LOCAL_KEY: str(),
    ACCESS_TOKEN_TTL_SEC: num({ default: 900 }),
    REFRESH_TOKEN_TTL_SEC: num({ default: 2592000 }),
    REFRESH_COOKIE_NAME: str({ default: "REFRESH-TOKEN" }),
    // Days a refresh token row stays after its expires_at before the cleanup job deletes it (#341).
    REFRESH_TOKEN_RETENTION_DAYS: positiveInt({ default: 30 }),

    // CORS
    CORS_ORIGINS: str({ default: "http://localhost:3001,http://localhost:3002" }),
    CORS_METHODS: str({ default: "GET,POST,PUT,DELETE,PATCH" }),
    CORS_ALLOWED_HEADERS: str({ default: "Content-Type,Authorization" }),
    CORS_EXPOSED_HEADERS: str({ default: "Content-Length" }),
    CORS_MAX_AGE: num({ default: 86400 }),

    // S3
    S3_BUCKET: str({ default: "hris" }),
    S3_REGION: str({ default: "auto" }),
    S3_ACCESS_KEY_ID: str({ default: "" }),
    S3_SECRET_ACCESS_KEY: str({ default: "" }),
    S3_ENDPOINT: str({ default: "" }),
    S3_PUBLIC_URL: url({ default: "https://cdn.example.com" }),
    S3_PRESIGNED_TTL_SEC: num({ default: 3600 }),

});

if (_env.ACCESS_TOKEN_TTL_SEC <= 0 || _env.REFRESH_TOKEN_TTL_SEC <= 0) {
    throw new Error("ACCESS_TOKEN_TTL_SEC and REFRESH_TOKEN_TTL_SEC must be positive");
}

if (!/^[0-9a-fA-F]{64}$/.test(_env.PASETO_LOCAL_KEY)) {
    throw new Error("PASETO_LOCAL_KEY must be exactly 32 bytes encoded as 64 hexadecimal characters");
}

const split = (s: string) =>
    s
        .split(",")
        .map((v) => v.trim())
        .filter(Boolean);

export const corsConfig = {
    origins: split(_env.CORS_ORIGINS),
    methods: split(_env.CORS_METHODS),
    allowedHeaders: split(_env.CORS_ALLOWED_HEADERS),
    exposedHeaders: split(_env.CORS_EXPOSED_HEADERS),
    maxAge: _env.CORS_MAX_AGE,
};

export const env = {
    ..._env,
    isDevelopment: _env.NODE_ENV === "development",
    isProduction: _env.NODE_ENV === "production",
    isTest: _env.NODE_ENV === "test",
};
