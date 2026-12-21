import type { Prisma } from "@prisma/client";
import { ConflictError, ForbiddenError, NotFoundError } from "../errors.js";

export type RoleAssignmentVia = "rbac" | "user";

export type AssignableRole = {
    id: string;
    slug: string;
    permissions: string[];
    division: { id: string; name: string; slug: string };
    position: { id: string; name: string; slug: string; is_system: boolean };
};

type ProtectableRole = { slug: string; position: { is_system: boolean } };
type ActorAccess = { permissions: string[]; is_system: boolean };

const ROLE_SELECT = {
    id: true,
    slug: true,
    permissions: true,
    division: { select: { id: true, name: true, slug: true, deleted_at: true } },
    position: { select: { id: true, name: true, slug: true, is_system: true } },
} satisfies Prisma.RoleSelect;

/** Developer and system Roles stay under system-actor control (#108). */
export function isProtectedRole(role: ProtectableRole): boolean {
    return role.slug === "developer" || role.position.is_system;
}

/** Keys in `required` that `held` does not contain, each once. Every key needs an exact match. */
export function missingPermissions(held: readonly string[], required: readonly string[]): string[] {
    const set = new Set(held);
    return [...new Set(required)].filter((key) => !set.has(key));
}

// Spec §8: the actor's access comes from the DB in the same transaction, never from token claims.
async function readActorAccess(tx: Prisma.TransactionClient, actorId: string): Promise<ActorAccess> {
    const actor = await tx.account.findUnique({
        where: { id: actorId },
        select: { status: true, role: { select: { permissions: true, position: { select: { is_system: true } } } } },
    });
    if (!actor || actor.status !== "ACTIVE") throw new ForbiddenError("Akun Anda tidak aktif");
    return { permissions: actor.role.permissions, is_system: actor.role.position.is_system };
}

/**
 * Protection and delegation rules for every path that sets a Role on an Account
 * (spec §8): PATCH /rbac/accounts/:id/role (via "rbac"), PATCH /users/:id/role and
 * POST /users (via "user"). Call inside `$transaction` after `takeLock(tx, RBAC_GRANT)`.
 * Pass `targetAccountId: null` for a new account.
 */
export async function assertRoleAssignable(
    tx: Prisma.TransactionClient,
    input: { actorId: string; targetAccountId: string | null; roleId: string; via: RoleAssignmentVia },
): Promise<AssignableRole> {
    // Rule 1: no change to the actor's own account.
    if (input.targetAccountId === input.actorId) {
        throw new ForbiddenError("Tidak dapat mengubah jabatan akun sendiri");
    }

    const role = await tx.role.findUnique({ where: { id: input.roleId }, select: ROLE_SELECT });
    if (!role) throw new NotFoundError("Jabatan tidak ditemukan");
    if (role.division.deleted_at !== null) {
        throw new ConflictError("Divisi jabatan ini disembunyikan", "ROLE_DIVISION_HIDDEN");
    }

    // Rule 4: lock the target row; read its current Role under the lock.
    let targetRole: ProtectableRole | null = null;
    if (input.targetAccountId !== null) {
        await tx.$queryRaw<Array<{ id: string }>>`SELECT id FROM accounts WHERE id = ${input.targetAccountId} FOR UPDATE`;
        const target = await tx.account.findUnique({
            where: { id: input.targetAccountId },
            select: { role: { select: { slug: true, position: { select: { is_system: true } } } } },
        });
        if (!target) throw new NotFoundError("Account tidak ditemukan");
        targetRole = target.role;
    }

    const actor = await readActorAccess(tx, input.actorId);
    const destinationProtected = isProtectedRole(role);

    // Rule 5: the User module never sets or changes a system Role.
    if (input.via === "user" && destinationProtected) {
        throw new ForbiddenError("Jabatan Developer atau System hanya dapat ditetapkan melalui RBAC");
    }
    // Rule 3 (and the User module for every actor): a protected account stays protected.
    if (targetRole && isProtectedRole(targetRole) && (input.via === "user" || !actor.is_system)) {
        throw new ForbiddenError("Akun dengan jabatan Developer atau System hanya dapat dikelola oleh akun System");
    }
    if (!actor.is_system) {
        // Rule 2 runs before delegation: a system Role has no keys and would pass the subset check.
        if (destinationProtected) {
            throw new ForbiddenError("Jabatan Developer atau System hanya dapat ditetapkan oleh akun System");
        }
        const missing = missingPermissions(actor.permissions, role.permissions);
        if (missing.length > 0) {
            throw new ForbiddenError(`Jabatan tujuan memuat hak akses di luar akses Anda: ${missing.join(", ")}`);
        }
    }

    return {
        id: role.id,
        slug: role.slug,
        permissions: role.permissions,
        division: { id: role.division.id, name: role.division.name, slug: role.division.slug },
        position: role.position,
    };
}

/**
 * Delegation rule for PUT /rbac/roles/:id/permissions (spec §8): a non-system actor
 * (per the DB) may add only keys that the actor holds now. Removing keys is free.
 * Call inside `$transaction` after `takeLock(tx, RBAC_GRANT)`.
 */
export async function assertPermissionsDelegable(
    tx: Prisma.TransactionClient,
    actorId: string,
    addedKeys: readonly string[],
): Promise<void> {
    if (addedKeys.length === 0) return;
    const actor = await readActorAccess(tx, actorId);
    if (actor.is_system) return;
    const missing = missingPermissions(actor.permissions, addedKeys);
    if (missing.length > 0) {
        throw new ForbiddenError(`Tidak dapat menambahkan hak akses yang tidak Anda miliki: ${missing.join(", ")}`);
    }
}
