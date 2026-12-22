import { useCallback, useEffect, useRef, useState } from "react";
import {
    clearInstallClosed,
    closeInstallCard,
    INSTALL_FALLBACK_MS,
    isAndroidChromium,
    isInstallClosed,
    isIosSafari,
    isStandalone,
    type BeforeInstallPromptEvent,
} from "@/lib/pwa-install";

/** What the card shows: nothing, the install button, the iOS steps, or the manual hint. */
export type PwaInstallMode = "hidden" | "prompt" | "ios" | "manual";

interface Options {
    /** The item on `/me` ignores "closed until", so an employee who closed the card can still find the action (AC154). */
    ignoreClosed?: boolean;
}

/**
 * The state of the install card. It reads the browser after the page mounts, so the server markup is empty (no hydration
 * mismatch, no flash on the installed app). It keeps the `beforeinstallprompt` event, hides on `appinstalled`, and falls back to
 * the manual hint when a Chromium browser on Android fires no event within 3 seconds (AC155).
 */
export function usePwaInstall({ ignoreClosed = false }: Options = {}) {
    const [mounted, setMounted] = useState(false);
    const [standalone, setStandalone] = useState(false);
    const [closed, setClosed] = useState(false);
    const [installed, setInstalled] = useState(false);
    const [hasEvent, setHasEvent] = useState(false);
    const [waited, setWaited] = useState(false);
    const [ios, setIos] = useState(false);
    const [androidChromium, setAndroidChromium] = useState(false);
    const promptEvent = useRef<BeforeInstallPromptEvent | null>(null);

    useEffect(() => {
        setStandalone(isStandalone(window));
        setIos(isIosSafari(navigator.userAgent, navigator.maxTouchPoints));
        setAndroidChromium(isAndroidChromium(navigator.userAgent));
        setClosed(isInstallClosed(window.localStorage, Date.now()));
        setMounted(true);

        const onPrompt = (event: Event) => {
            // The browser would show its own mini bar; the card owns the prompt.
            event.preventDefault();
            promptEvent.current = event as BeforeInstallPromptEvent;
            setHasEvent(true);
        };
        const onInstalled = () => {
            clearInstallClosed(window.localStorage);
            promptEvent.current = null;
            setInstalled(true);
            setHasEvent(false);
        };
        window.addEventListener("beforeinstallprompt", onPrompt);
        window.addEventListener("appinstalled", onInstalled);
        const timer = window.setTimeout(() => setWaited(true), INSTALL_FALLBACK_MS);
        return () => {
            window.removeEventListener("beforeinstallprompt", onPrompt);
            window.removeEventListener("appinstalled", onInstalled);
            window.clearTimeout(timer);
        };
    }, []);

    const close = useCallback(() => {
        closeInstallCard(window.localStorage, Date.now());
        setClosed(true);
    }, []);

    /** Run the saved prompt once. "accepted" hides the card; "dismissed" counts as closed for 14 days. A failed prompt leaves the card as it was. */
    const install = useCallback(async () => {
        const event = promptEvent.current;
        if (!event) return;
        promptEvent.current = null;
        setHasEvent(false);
        try {
            await event.prompt();
            const choice = await event.userChoice;
            if (choice.outcome === "accepted") setInstalled(true);
            else close();
        } catch {
            promptEvent.current = event;
            setHasEvent(true);
        }
    }, [close]);

    let mode: PwaInstallMode = "hidden";
    const blocked = !mounted || standalone || installed || (closed && !ignoreClosed);
    if (!blocked) {
        if (hasEvent) mode = "prompt";
        else if (ios) mode = "ios";
        else if (androidChromium && waited) mode = "manual";
    }
    return { mode, install, close };
}
