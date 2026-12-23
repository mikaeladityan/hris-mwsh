// The checks behind the install card (schedule BR63, ui.md → Kartu Pasang Aplikasi). Pure functions over a window, a user agent,
// and a storage, so a test passes fakes. The only value that the app stores is the time until which the card stays closed:
// no account data, no token.

/** The `localStorage` key of the "closed until" time (milliseconds since the epoch). */
export const INSTALL_CLOSED_KEY = "hris.pwa-install.closed-until";
/** How long the card stays closed after `Tutup` or a dismissed prompt. */
export const INSTALL_CLOSED_DAYS = 14;
/** The wait for `beforeinstallprompt` before the card shows the manual hint (AC155). */
export const INSTALL_FALLBACK_MS = 3000;

const DAY_MS = 86_400_000;

interface StandaloneWindow {
    /** Absent in a few old browsers and in the test DOM; the check then reads the iOS flag only. */
    matchMedia?: (query: string) => { matches: boolean };
    navigator: object;
}

/** True inside an installed app: the display mode is standalone, or iOS sets `navigator.standalone`. */
export function isStandalone(win: StandaloneWindow): boolean {
    const byMode = typeof win.matchMedia === "function" && win.matchMedia("(display-mode: standalone)").matches;
    return byMode || ("standalone" in win.navigator && win.navigator.standalone === true);
}

/** An iPhone or iPad with Safari itself. Another iOS browser (Chrome, Firefox, Edge, Opera, or an in-app view) has no "Tambah ke Layar Utama" in the same place. */
export function isIosSafari(userAgent: string, maxTouchPoints = 0): boolean {
    const apple = /iPhone|iPad|iPod/.test(userAgent) || (/Macintosh/.test(userAgent) && maxTouchPoints > 1);
    if (!apple) return false;
    return /Safari\//.test(userAgent) && !/CriOS|FxiOS|EdgiOS|OPiOS|GSA\/|FBAN|FBAV|Instagram|Line\//.test(userAgent);
}

/**
 * A Chromium browser (Chrome, Edge, Samsung Internet) on Android or on a computer: it installs the app and fires
 * `beforeinstallprompt` when the browser decides that the app is installable. It may fire no event (for example while a
 * browser profile has not met the engagement rule), and then the card shows the manual hint. Firefox, Opera, and Safari on a Mac
 * have no install menu item of the same name, so they get nothing. iOS is handled apart (`isIosSafari`).
 */
export function isChromium(userAgent: string): boolean {
    return /Chrome\/|Chromium\/|EdgA\/|Edg\/|SamsungBrowser\//.test(userAgent) && !/Firefox\/|OPR\/|CriOS|FxiOS|EdgiOS/.test(userAgent);
}

type ClosedStorage = Pick<Storage, "getItem" | "setItem" | "removeItem">;

/** The time until which the card stays closed, or `null` when it is not closed. A bad value counts as not closed. */
export function readClosedUntil(storage: ClosedStorage): number | null {
    try {
        const raw = storage.getItem(INSTALL_CLOSED_KEY);
        const value = raw === null ? Number.NaN : Number(raw);
        return Number.isFinite(value) ? value : null;
    } catch {
        return null;
    }
}

export function isInstallClosed(storage: ClosedStorage, now: number): boolean {
    const until = readClosedUntil(storage);
    return until !== null && now < until;
}

export function closeInstallCard(storage: ClosedStorage, now: number): void {
    try {
        storage.setItem(INSTALL_CLOSED_KEY, String(now + INSTALL_CLOSED_DAYS * DAY_MS));
    } catch {
        // A browser that refuses storage shows the card again on the next visit.
    }
}

export function clearInstallClosed(storage: ClosedStorage): void {
    try {
        storage.removeItem(INSTALL_CLOSED_KEY);
    } catch {
        // Nothing was stored.
    }
}

/** The event that Chromium fires when the app can be installed. It is not in the DOM typings. */
export interface BeforeInstallPromptEvent extends Event {
    prompt: () => Promise<void>;
    userChoice: Promise<{ outcome: "accepted" | "dismissed" }>;
}
