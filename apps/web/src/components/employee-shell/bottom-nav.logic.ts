/**
 * The path of the only current item of the bottom navigation (schedule AC160): the longest item path that holds the page.
 * `/me` is a prefix of every page of the shell, so a plain prefix match would mark Akun everywhere.
 */
export function currentNavPath(pathname: string, paths: readonly string[]): string | null {
    const page = pathname.replace(/\/+$/, "");
    const matches = paths.filter((path) => page === path || page.startsWith(`${path}/`));
    return matches.sort((a, b) => b.length - a.length)[0] ?? null;
}
