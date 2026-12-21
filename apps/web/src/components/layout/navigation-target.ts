import type { SidebarItemConfig } from "./sidebar.config";

/**
 * True only for a same-origin path. A browser reads a backslash as "/" in a URL, so "/" + backslash + "host" is refused like "//host".
 */
export function isInternalNavigationUrl(url: string | undefined): url is string {
    return url !== undefined && url.startsWith("/") && !url.startsWith("//") && !url.includes("\\");
}

export function navigationTarget(item: SidebarItemConfig, _pathname: string, _search: unknown) {
    if (!isInternalNavigationUrl(item.url)) return null;
    return {
        to: item.url,
        search: item.badge !== undefined ? item.badgeSearch : undefined,
    };
}
