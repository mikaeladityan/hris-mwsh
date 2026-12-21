import type { SidebarGroupConfig, SidebarItemConfig } from "./sidebar.config";
import { isInternalNavigationUrl } from "./navigation-target";

export interface NavigationEntry {
    id: string;
    title: string;
    group: string;
    context: string;
    item: SidebarItemConfig;
    words: string[];
}

function words(text: string): string[] {
    return text.toLowerCase().match(/[\p{L}\p{N}]+/gu) ?? [];
}

/** Flatten visible metadata only; callers apply the shared visibility rules first. */
export function buildNavigationCatalog(groups: SidebarGroupConfig[], accountItems: SidebarItemConfig[]): NavigationEntry[] {
    const entries = new Map<string, NavigationEntry>();

    function visit(items: SidebarItemConfig[], group: string, parents: string[], aliases: readonly string[]) {
        for (const item of items) {
            const inheritedAliases = [...aliases, ...(item.keywords ?? [])];
            if (item.title && isInternalNavigationUrl(item.url)) {
                const id = item.url;
                const searchableWords = words([item.title, ...parents, ...inheritedAliases].join(" "));
                const existing = entries.get(id);
                if (existing) existing.words.push(...searchableWords);
                else entries.set(id, { id, title: item.title, group, context: parents.join(" › "), item, words: searchableWords });
            }
            if (item.items) visit(item.items, group, item.title ? [...parents, item.title] : parents, inheritedAliases);
        }
    }

    for (const group of groups) {
        const label = group.label ?? "Umum";
        visit(group.items, label, [label], group.keywords ?? []);
    }
    visit(accountItems, "Akun Saya", ["Akun Saya"], []);
    return [...entries.values()];
}

/** Match every query word by prefix while retaining source order. */
export function searchNavigation(entries: NavigationEntry[], query: string): NavigationEntry[] {
    const queryWords = words(query);
    return entries.filter(entry => queryWords.every(queryWord => entry.words.some(word => word.startsWith(queryWord))));
}
