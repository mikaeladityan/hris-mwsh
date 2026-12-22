// Runtime allowlist of the API paths the BFF may call (ADR 0033 §1, BR6, X3).
// The type forces one entry per key of `paths` in the locked contract: a missing or extra key is a type error.
// `api.server.test.ts` also compares the keys with `packages/contract/openapi.bundled.yaml`.
import type { paths } from "@hris/contract/api.gen";

export type HttpMethod = "get" | "put" | "post" | "delete" | "patch";
export type ApiPath = keyof paths;

const API_PATH_METHODS: Record<ApiPath, readonly HttpMethod[]> = {
  "/api/auth/login": ["post"],
  "/api/auth/refresh": ["post"],
  "/api/auth/logout": ["post"],
  "/api/auth/me": ["get"],
  "/api/app/activity-logs": ["get"],
  "/api/app/activity-logs/clean": ["post"],
  "/api/app/activity-logs/clean/{jobId}": ["get"],
  "/api/app/master/users": ["get"],
  "/api/app/me": ["get", "patch"],
  "/api/app/me/photo": ["post", "delete"],
  "/api/app/me/password": ["patch"],
  "/api/app/me/act-as": ["get"],
  "/api/app/me/act-as/targets": ["get"],
  "/api/app/me/act-as/session": ["post", "delete"],
  "/api/app/me/act-as/session/resume": ["post"],
  "/api/app/me/addresses": ["get", "post"],
  "/api/app/me/addresses/{id}": ["delete", "patch"],
  "/api/app/me/addresses/{id}/default": ["patch"],
  "/api/app/me/notifications": ["get"],
  "/api/app/me/notifications/unread-count": ["get"],
  "/api/app/me/notifications/{slug}/read": ["post"],
  "/api/app/me/push/config": ["get"],
  "/api/app/me/push/subscriptions": ["put"],
  "/api/app/me/push/subscriptions/{endpoint_hash}": ["get", "delete"],
  "/api/app/me/signature": ["get", "post", "delete"],
  "/api/app/users": ["get", "post"],
  "/api/app/users/role-options": ["get"],
  "/api/app/users/{id}": ["get"],
  "/api/app/users/{id}/profile": ["patch"],
  "/api/app/users/{id}/role": ["patch"],
  "/api/app/users/{id}/status": ["patch"],
  "/api/app/users/{id}/reset-password": ["post"],
  "/api/app/users/{id}/hard": ["delete"],
  "/api/app/users/{id}/act-as-grant": ["get", "put", "delete"],
  "/api/app/rbac/divisions": ["get", "post"],
  "/api/app/rbac/divisions/tree": ["get"],
  "/api/app/rbac/divisions/{id}": ["get", "patch"],
  "/api/app/rbac/divisions/{id}/visibility": ["patch"],
  "/api/app/rbac/divisions/{id}/hard": ["delete"],
  "/api/app/rbac/positions": ["get", "post"],
  "/api/app/rbac/positions/order": ["put"],
  "/api/app/rbac/positions/{id}": ["delete", "patch"],
  "/api/app/rbac/roles": ["get", "post"],
  "/api/app/rbac/roles/{id}": ["get", "delete"],
  "/api/app/rbac/roles/{id}/permissions": ["put"],
  "/api/app/rbac/permissions": ["get"],
  "/api/app/rbac/accounts": ["get"],
  "/api/app/rbac/accounts/{id}/companies": ["get", "put"],
  "/api/app/rbac/accounts/{id}/role": ["patch"],
  "/api/app/settings/parameters": ["get"],
  "/api/app/settings/parameters/{key}": ["get"],
  "/api/app/settings/parameters/{key}/versions": ["get", "post"],
  "/api/app/settings/parameters/{key}/versions/{versionId}": ["put"],
  "/api/app/settings/parameters/{key}/versions/{versionId}/cancel": ["post"],
  "/api/app/settings/parameters/{key}/impact": ["get"],
  "/api/app/settings/history": ["get"],
  "/api/app/settings/changes": ["get"],
  "/api/app/settings/changes/{changeId}": ["get"],
  "/api/app/settings/changes/{changeId}/approve": ["post"],
  "/api/app/settings/changes/{changeId}/reject": ["post"],
  "/api/app/settings/workflows": ["get"],
  "/api/app/settings/workflows/{key}": ["get"],
  "/api/app/settings/workflows/{key}/versions": ["get", "post"],
  "/api/app/settings/workflows/{key}/versions/{versionId}": ["get"],
  "/api/app/settings/templates": ["get"],
  "/api/app/settings/templates/{key}": ["get"],
  "/api/app/settings/templates/{key}/versions": ["get", "post"],
  "/api/app/settings/companies": ["get", "post"],
  "/api/app/settings/companies/{id}": ["patch", "delete"],
  "/api/app/settings/locations": ["get", "post"],
  "/api/app/settings/locations/{id}": ["patch", "delete"],
  "/api/app/settings/reference-lists/{kind}/items": ["get", "post"],
  "/api/app/settings/reference-lists/{kind}/items/{id}": ["patch", "delete"],
  "/api/app/settings/scope-targets": ["get"],
  "/api/app/settings/lookups/companies": ["get"],
  "/api/app/settings/lookups/locations": ["get"],
  "/api/app/settings/lookups/reference-lists/{kind}": ["get"],
};

export const API_PATHS: readonly ApiPath[] = Object.keys(API_PATH_METHODS) as ApiPath[];

const hasOwn = (path: string): path is ApiPath => Object.hasOwn(API_PATH_METHODS, path);

/** True only for a key of `paths`, so a client-built string can never pick the target. */
export const isApiPath = (path: string): path is ApiPath => hasOwn(path);

export const apiPathAllows = (path: ApiPath, method: string): boolean =>
  (API_PATH_METHODS[path] as readonly string[]).includes(method.toLowerCase());
