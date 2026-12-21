import type { AuthUser } from "./auth.schema";

type RoleDisplaySource = Partial<Pick<AuthUser, "role" | "position" | "division">>;

const clean = (value: unknown): string => (typeof value === "string" ? value.trim() : "");

/**
 * Display name of the account's Role: "<Division> · <Position>".
 * Login, refresh and /api/auth/me keep `role` (slug), `position` and `division`.
 * A session cached before deploy can lack `position` or `division`. The helper
 * then falls back to the Position name, then to the Role slug, and never throws.
 */
export function roleDisplayName(user: RoleDisplaySource | null | undefined): string {
    if (!user) return "";
    const division = clean(user.division?.name);
    const position = clean(user.position?.name);
    if (division && position) return `${division} · ${position}`;
    return position || clean(user.role);
}
