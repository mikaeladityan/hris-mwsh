const HOME_PATH = "/me/home";
const ANNOUNCEMENTS_PATH = "/me/announcements";

/**
 * The path of the only current item of the bottom navigation (schedule AC160): the longest item path that holds the page.
 * `/me` is a prefix of every page of the shell, so a plain prefix match would mark Akun everywhere.
 */
export function currentNavPath(pathname: string, paths: readonly string[]): string | null {
    const page = pathname.replace(/\/+$/, "");
    // Pengumuman is not an item (user decision 2026-12-25): the Beranda card opens it, so its pages mark Beranda.
    if (page === ANNOUNCEMENTS_PATH || page.startsWith(`${ANNOUNCEMENTS_PATH}/`)) return HOME_PATH;
    const matches = paths.filter((path) => page === path || page.startsWith(`${path}/`));
    return matches.sort((a, b) => b.length - a.length)[0] ?? null;
}

/**
 * The page above a page of the shell (AC161): its menu item, or `null` on a page of a menu item. The bell opens the
 * notifications from every page, so they belong to Beranda and not to Akun.
 */
export function parentPath(pathname: string, paths: readonly string[]): string | null {
    const page = pathname.replace(/\/+$/, "");
    if (page === "/me/notifications") return HOME_PATH;
    const item = currentNavPath(page, paths);
    return item === page ? null : item;
}
