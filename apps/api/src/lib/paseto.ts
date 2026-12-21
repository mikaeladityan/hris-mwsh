import { createSecretKey } from "node:crypto";
import { randomBytes } from "node:crypto";
import { V3 } from "paseto";
import { env } from "../config/env.js";

export type AccessClaims = {
    sub: string;
    role: string;
    perms: string[];
    is_system: boolean;
    email: string;
    // Session family (RefreshToken.family_id) of this login.
    fid?: string;
    // Act-as session (ADR 0007): the real actor. `sub`, `role`, and `email` then name the target.
    act?: { sub: string; email: string; sid: string };
    // Issue time (ISO 8601), set by the PASETO library from `issuedAt` or the encryption time; the account revocation entry compares against it.
    iat?: string;
    type: "access";
};
export type RefreshClaims = {
    sub: string;
    jti: string;
    fid: string;
    type: "refresh";
};

function getKey() {
    return createSecretKey(Buffer.from(env.PASETO_LOCAL_KEY, "hex"));
}

function makeExp(ttlSeconds: number): string {
    return new Date(Date.now() + ttlSeconds * 1000).toISOString();
}

/**
 * `expiresAt` replaces the default TTL: an act-as token ends with its session (BR9).
 * `issuedAt` sets `iat` (and the default `exp` base). Login and refresh take it under the account session lock,
 * in the transaction that reads the Role, so the account revocation time orders against it (L168).
 */
export async function encryptAccess(
    claims: Omit<AccessClaims, "type">,
    options: { expiresAt?: Date; issuedAt?: Date } = {},
): Promise<string> {
    const issuedAt = options.issuedAt ?? new Date();
    const exp = options.expiresAt
        ? options.expiresAt.toISOString()
        : new Date(issuedAt.getTime() + env.ACCESS_TOKEN_TTL_SEC * 1000).toISOString();
    return V3.encrypt({ ...claims, type: "access", exp }, getKey(), { now: issuedAt });
}

export async function encryptRefresh(
    claims: Omit<RefreshClaims, "type">,
): Promise<string> {
    return V3.encrypt(
        { ...claims, type: "refresh", exp: makeExp(env.REFRESH_TOKEN_TTL_SEC) },
        getKey(),
    );
}

export async function decryptAccess(token: string): Promise<AccessClaims> {
    const payload = (await V3.decrypt(token, getKey())) as AccessClaims;
    if (payload.type !== "access") throw new Error("Not an access token");
    return payload;
}

/**
 * The one case that may read a token past its `exp`: an act-as access token, so the caller can end
 * its session (cleanup on the expiry path). A token that does not decrypt, is not an access token,
 * has no `act` claim, or has not expired throws; the caller then answers as for any bad token.
 */
export async function decryptExpiredActAs(token: string): Promise<AccessClaims & { act: NonNullable<AccessClaims["act"]> }> {
    const payload = (await V3.decrypt(token, getKey(), { ignoreExp: true })) as AccessClaims & { exp?: string };
    if (payload.type !== "access" || !payload.act) throw new Error("Not an act-as access token");
    if (!payload.exp || Date.parse(payload.exp) > Date.now()) throw new Error("Token has not expired");
    return { ...payload, act: payload.act };
}

export async function decryptRefresh(token: string): Promise<RefreshClaims> {
    const payload = (await V3.decrypt(token, getKey())) as RefreshClaims;
    if (payload.type !== "refresh") throw new Error("Not a refresh token");
    return payload;
}

export function newJti(): string {
    return randomBytes(32).toString("hex");
}

export function newFamilyId(): string {
    return randomBytes(16).toString("hex");
}
