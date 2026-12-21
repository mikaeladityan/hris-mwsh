import { useAtomValue } from "jotai";
import { actAsGenerationAtom, currentUserAtom, isActAsAtom } from "@/features/auth/auth.store";
import type { AuthUser } from "@/features/auth/auth.schema";
import type { jotaiStore } from "@/lib/store";

export type AuthScopeInput = { user: AuthUser | null; actAsActive: boolean; generation: number };

/** Identifies the effective session without exposing credentials. */
export function authScope({ user, actAsActive, generation }: AuthScopeInput): string {
    if (user === null) return "";
    const grants = [...(user.permissions ?? [])].sort();
    return JSON.stringify([user.id, actAsActive, generation, user.role, user.is_system === true, grants]);
}

export function authScopeFromStore(store: typeof jotaiStore): string {
    return authScope({ user: store.get(currentUserAtom), actAsActive: store.get(isActAsAtom), generation: store.get(actAsGenerationAtom) });
}

export function useAuthScope(): string {
    const user = useAtomValue(currentUserAtom);
    const actAsActive = useAtomValue(isActAsAtom);
    const generation = useAtomValue(actAsGenerationAtom);
    return authScope({ user, actAsActive, generation });
}
