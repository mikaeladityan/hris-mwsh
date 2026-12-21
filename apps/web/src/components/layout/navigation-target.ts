import type { SidebarItemConfig } from "./sidebar.config";

export function isInternalNavigationUrl(url: string | undefined): url is string {
    return url !== undefined && url.startsWith("/") && !url.startsWith("//");
}

export function navigationTarget(item: SidebarItemConfig, _pathname: string, _search: unknown) {
    if (!isInternalNavigationUrl(item.url)) return null;
    return {
        to: item.url,
        search: item.badge !== undefined ? item.badgeSearch : undefined,
    };
}
