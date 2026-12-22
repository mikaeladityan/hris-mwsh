// The one check of a link that the page follows: a notification row link and the `link` of a service worker message.
import { isInternalNavigationUrl } from "@/components/layout/navigation-target";

/**
 * One leading "/", no "//", no backslash, and no control character. A browser strips a tab or a newline from a URL,
 * so "/" + tab + "/host" would become "//host" (FS04, AC67). `public/sw.js` holds the first check of a push link.
 */
export function isSafePushLink(link: unknown): link is string {
    if (typeof link !== "string" || !isInternalNavigationUrl(link)) return false;
    for (let i = 0; i < link.length; i += 1) {
        const code = link.charCodeAt(i);
        if (code < 32 || code === 127) return false;
    }
    return true;
}
