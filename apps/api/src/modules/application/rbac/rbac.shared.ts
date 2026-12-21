import { bodyLimit } from "hono/body-limit";
import { PayloadTooLargeError } from "../../../lib/errors.js";
import type { PermissionKey } from "../../../lib/permissions.js";

/**
 * Spec §8: any RBAC key opens the RBAC read endpoints. Each read route calls
 * requireAnyPerm(...RBAC_READ_KEYS). These responses hold no Account data;
 * the Account list has its own gate.
 */
export const RBAC_READ_KEYS = [
    "system:division:manage",
    "system:position:manage",
    "system:role:manage",
    "system:account:assign",
] as const satisfies readonly PermissionKey[];

/** 64 KiB cap for the RBAC array bodies (Role permissions, Position order). */
export const RBAC_BODY_LIMIT = bodyLimit({
    maxSize: 64 * 1024,
    onError: () => {
        throw new PayloadTooLargeError("RBAC request body exceeds 64 KiB");
    },
});
