import { useState } from "react";
import { Smartphone } from "lucide-react";
import { Button } from "@/components/ui/button";
import { InstallStepsSheet } from "./install-steps-sheet";
import { MenuRowContent, menuRowClass } from "./menu-row";
import { usePwaInstall } from "./use-pwa-install";

/**
 * The row "Pasang Aplikasi" on `/me` (Akun). Same action as the card: the button on Android, the steps in a `Sheet` on iOS.
 * It ignores "closed until", so an employee who closed the card still finds the action (AC154). It hides inside the installed app.
 */
export function InstallAppItem() {
    const { mode, install } = usePwaInstall({ ignoreClosed: true });
    const [open, setOpen] = useState(false);
    if (mode === "hidden") return null;

    return (
        <>
            <Button type="button" variant="ghost" className={menuRowClass} onClick={() => (mode === "prompt" ? void install() : setOpen(true))}>
                <MenuRowContent icon={Smartphone} label="Pasang Aplikasi" />
            </Button>
            {mode !== "prompt" && <InstallStepsSheet open={open} onOpenChange={setOpen} variant={mode} />}
        </>
    );
}
