import { Download, X } from "lucide-react";
import { Alert, AlertDescription } from "@/components/ui/alert";
import { Button } from "@/components/ui/button";
import { InstallSteps, MANUAL_HINT } from "./install-steps-sheet";
import { usePwaInstall } from "./use-pwa-install";

interface Props {
    /** Another banner holds the slot (the privacy notice): one strip for each page, so the card waits (AC154). */
    blocked?: boolean;
}

/**
 * The install card of Beranda (`/me/home`) (BR63; ui.md → Kartu Pasang Aplikasi): an info message strip that the employee can close.
 * Chrome and Edge with the event get the button, iOS Safari gets the steps, a Chromium browser without the event (Android or
 * computer) gets the manual hint after 3 seconds. It renders nothing on the server, inside the installed app, and while it is closed.
 */
export function InstallCard({ blocked = false }: Props) {
    const { mode, install, close } = usePwaInstall();
    if (blocked || mode === "hidden") return null;

    return (
        <Alert data-testid="install-card" className="border-info/25 bg-info/10 text-info" role="region" aria-label="Pasang aplikasi">
            <Download aria-hidden />
            <AlertDescription className="flex flex-col gap-2 text-foreground">
                {mode === "prompt" && <p>Pasang aplikasi di layar utama agar jadwal terbuka lebih cepat, tanpa membuka peramban.</p>}
                {mode === "ios" && (
                    <>
                        <p>Pasang aplikasi di layar utama.</p>
                        <InstallSteps />
                    </>
                )}
                {mode === "manual" && <p>{MANUAL_HINT}</p>}
                <div className="flex flex-wrap items-center gap-2">
                    {mode === "prompt" && (
                        // The punch link of Beranda is the only primary action of the page (DS-B01).
                        <Button type="button" size="sm" variant="outline" className="min-h-11" onClick={() => void install()}>
                            Pasang Aplikasi
                        </Button>
                    )}
                    <Button type="button" size="sm" variant="ghost" className="min-h-11" onClick={close}>
                        <X aria-hidden className="size-4" /> Tutup
                    </Button>
                </div>
            </AlertDescription>
        </Alert>
    );
}
