/**
 * Environment flag shared by the isomorphic code. The browser never talks to the Go API (ADR 0033): the backend origin
 * and the cookie forwarding live in the server-only wrapper `lib/api.server.ts`.
 */
export const isServer = typeof window === "undefined";
