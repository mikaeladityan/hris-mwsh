import { useEffect, useState } from "react";
import { useQuery, useQueryClient } from "@tanstack/react-query";
import { useRouter } from "@tanstack/react-router";
import { useAtomValue, useSetAtom } from "jotai";
import { Loader2 } from "lucide-react";
import { Alert, AlertDescription } from "@/components/ui/alert";
import { Button } from "@/components/ui/button";
import { Skeleton } from "@/components/ui/skeleton";
import { isActAsAtom, ownAccountIdAtom } from "@/features/auth/auth.store";
import { ApiClientError, apiErrorCode } from "@/lib/api-error";
import { errorAtom, notificationAtom } from "@/shared/store";
import {
    clearPushMarker,
    ensureServiceWorker,
    isPushSupported,
    needsIosInstall,
    subscribePush,
    toRegisterBody,
    unsubscribeBrowser,
    writePushMarker,
} from "../push-browser";
import { PUSH_KEY, PUSH_SYNC_KEY, pushSyncQueries } from "../push.queries";
import { deriveRegionState, handlePushMessage, type BrowserSubscription, type RegionState } from "../push-sync";
import { useActionPushRemove, useFormPushRegister, usePushConfig, usePushStatus } from "../use.push";

const TITLE = "Notifikasi perangkat";

// Texts of ui.md → Region states and Toasts.
const TEXT = {
    iosInstall:
        "Untuk menerima notifikasi di iPhone atau iPad, tambahkan HRIS ke Layar Utama: ketuk Bagikan, lalu Tambah ke Layar Utama. Buka HRIS dari ikon itu.",
    denied: "Notifikasi diblokir di browser ini. Izinkan notifikasi untuk HRIS di pengaturan situs, lalu muat ulang halaman.",
    off: "Terima notifikasi di perangkat ini saat HRIS tertutup.",
    on: "Notifikasi perangkat aktif.",
    enable: "Aktifkan Notifikasi Perangkat",
    disable: "Matikan Notifikasi Perangkat",
    enabled: "Notifikasi perangkat diaktifkan.",
    disabled: "Notifikasi perangkat dimatikan.",
    enableFailed: "Notifikasi perangkat gagal diaktifkan. Coba lagi.",
    disableFailed: "Notifikasi perangkat gagal dimatikan. Coba lagi.",
    deviceLimit: "Batas 10 perangkat tercapai. Matikan notifikasi di perangkat lain.",
    keyMismatch: "Pengaturan notifikasi berubah. Muat ulang halaman, lalu coba lagi.",
} as const;

const enableErrorMessage = (error: unknown): string => {
    const code = apiErrorCode(error);
    if (code === "PUSH_DEVICE_LIMIT") return TEXT.deviceLimit;
    if (code === "PUSH_KEY_MISMATCH") return TEXT.keyMismatch;
    return TEXT.enableFailed;
};

/** The input of the shell sync, or `null` when a step must not run: no support, act-as, no account, or no permission. */
function useSyncInput() {
    const queryClient = useQueryClient();
    const isActAs = useAtomValue(isActAsAtom);
    const accountId = useAtomValue(ownAccountIdAtom);
    const supported = isPushSupported();
    const granted = supported && Notification.permission === "granted";
    return supported && granted && !isActAs && accountId !== null ? { accountId, queryClient } : null;
}

/**
 * Always mounted with the bell. It runs the shell-load steps once per page load (a query, N6) and listens to the
 * messages of the service worker. The page checks a `navigate` link again before it navigates (AC67).
 */
export function PushShellSync() {
    const queryClient = useQueryClient();
    const router = useRouter();
    const syncInput = useSyncInput();
    useQuery(pushSyncQueries.sync(syncInput));

    // External system: DOM listener with a cleanup (FT05 accepted effect).
    useEffect(() => {
        if (!isPushSupported()) return;
        const onMessage = (event: MessageEvent) =>
            handlePushMessage(event.data, {
                navigate: (link) => router.history.push(link),
                resync: () => {
                    void queryClient.invalidateQueries({ queryKey: [PUSH_SYNC_KEY], type: "all" });
                    void queryClient.invalidateQueries({ queryKey: [PUSH_KEY], type: "all" });
                },
            });
        const worker = navigator.serviceWorker;
        worker.addEventListener("message", onMessage);
        return () => worker.removeEventListener("message", onMessage);
    }, [router, queryClient]);

    return null;
}

function usePushRegion(): { state: RegionState; accountId: string | null; publicKey: string | null; hash: string | null; setPrompted(p: NotificationPermission): void } {
    const isActAs = useAtomValue(isActAsAtom);
    const accountId = useAtomValue(ownAccountIdAtom);
    const [prompted, setPrompted] = useState<NotificationPermission | null>(null);
    const supported = isPushSupported();
    const permission = prompted ?? (supported ? Notification.permission : "default");

    const config = usePushConfig();
    const syncInput = useSyncInput();
    const sync = useQuery(pushSyncQueries.sync(syncInput));
    const syncPending = syncInput !== null && sync.status === "pending";
    const browserEnabled = supported && !isActAs && config.data?.enabled === true && !syncPending;
    const browser = useQuery(pushSyncQueries.browser(browserEnabled));
    const hash = browser.data ?? null;
    const status = usePushStatus(hash);

    const state = deriveRegionState({
        isActAs,
        supported,
        iosInstall: needsIosInstall(),
        permission,
        config: { loading: config.isPending, enabled: config.data?.enabled === true },
        syncPending,
        browser: { loading: browserEnabled && browser.isPending, hash },
        status: { loading: hash !== null && status.isPending, registered: status.data != null },
    });
    return { state, accountId, publicKey: config.data?.public_key ?? null, hash, setPrompted };
}

/** Footer of the popover `Notifikasi`: one status line and at most one outline button (ui.md → Web Push device control). */
export function PushDeviceControl() {
    const { state, accountId, publicKey, hash, setPrompted } = usePushRegion();
    const queryClient = useQueryClient();
    const register = useFormPushRegister();
    const remove = useActionPushRemove();
    const setNotification = useSetAtom(notificationAtom);
    const setError = useSetAtom(errorAtom);
    const [busy, setBusy] = useState(false);

    const refresh = () => queryClient.invalidateQueries({ queryKey: [PUSH_KEY], type: "all" });

    // The permission prompt needs the user gesture, so `requestPermission` is the first await of the click handler.
    const enable = async () => {
        if (busy || accountId === null) return;
        setBusy(true);
        let subscription: BrowserSubscription | null = null;
        try {
            const permission = Notification.permission === "default" ? await Notification.requestPermission() : Notification.permission;
            setPrompted(permission);
            if (permission !== "granted") return;
            if (!publicKey) throw new Error("The push config has no public key");
            subscription = await subscribePush(await ensureServiceWorker(), publicKey);
            await register.mutateAsync(toRegisterBody(subscription));
            writePushMarker(localStorage, accountId);
            setNotification({ title: TITLE, message: TEXT.enabled });
        } catch (error) {
            // A subscription with no row would only wait for the next shell load to be dropped.
            await subscription?.unsubscribe().catch(() => false);
            setError({ message: enableErrorMessage(error) });
        } finally {
            setBusy(false);
            void refresh();
        }
    };

    const disable = async () => {
        if (busy || hash === null) return;
        setBusy(true);
        try {
            await unsubscribeBrowser();
            clearPushMarker(localStorage);
            // A 404 means the row is already gone: the result is the same (api.md → Delete response).
            await remove.mutateAsync(hash).catch((error: unknown) => {
                if (!(error instanceof ApiClientError) || error.status !== 404) throw error;
            });
            setNotification({ title: TITLE, message: TEXT.disabled });
        } catch {
            setError({ message: TEXT.disableFailed });
        } finally {
            setBusy(false);
            void refresh();
        }
    };

    if (state === "hidden") return null;

    return (
        <div className="flex flex-col gap-2 border-t border-border p-3" data-testid="push-device-control">
            {state === "checking" && <Skeleton className="h-4 w-full" />}
            {state === "ios-install" && (
                <Alert>
                    <AlertDescription>{TEXT.iosInstall}</AlertDescription>
                </Alert>
            )}
            {state === "denied" && (
                <Alert variant="warning">
                    <AlertDescription>{TEXT.denied}</AlertDescription>
                </Alert>
            )}
            {(state === "off" || state === "on") && (
                <>
                    <p className="text-xs text-muted-foreground">{state === "on" ? TEXT.on : TEXT.off}</p>
                    <Button
                        type="button"
                        variant="outline"
                        size="sm"
                        disabled={busy}
                        aria-busy={busy}
                        onClick={() => void (state === "on" ? disable() : enable())}
                    >
                        {busy && <Loader2 className="size-3.5 animate-spin" aria-hidden />}
                        {state === "on" ? TEXT.disable : TEXT.enable}
                    </Button>
                </>
            )}
        </div>
    );
}
