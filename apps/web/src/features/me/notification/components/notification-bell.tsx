import { useState } from "react";
import { useRouter } from "@tanstack/react-router";
import { useAtomValue } from "jotai";
import { Bell } from "lucide-react";
import { Button } from "@/components/ui/button";
import { Popover, PopoverContent, PopoverTrigger } from "@/components/ui/popover";
import { Tooltip, TooltipContent, TooltipTrigger } from "@/components/ui/tooltip";
import { isActAsAtom } from "@/features/auth/auth.store";
import { isInternalNavigationUrl } from "@/components/layout/navigation-target";
import type { ResponseNotificationDTO } from "@/lib/contract-types";
import { useActionNotificationRead, useNotificationCount } from "../use.notification";
import { NotificationList } from "./notification-list";
import { PushDeviceControl, PushShellSync } from "./push-device-control";

const BADGE_MAX = 99;

/** Topbar bell: every signed-in account reads its own notifications (the API scopes the list to the caller). */
export function NotificationBell() {
    const [open, setOpen] = useState(false);
    const router = useRouter();
    const isActAs = useAtomValue(isActAsAtom);
    const count = useNotificationCount();
    const markRead = useActionNotificationRead();
    const unread = count.data?.unread_count ?? 0;

    // Navigation does not wait for the mark read. Act-as never writes the target's read state (AC45).
    // Only an in-app path is followed; an external or empty link only marks the row read.
    const select = (row: ResponseNotificationDTO) => {
        if (row.read_at === null && !isActAs) markRead.mutate(row.slug);
        setOpen(false);
        if (isInternalNavigationUrl(row.link ?? undefined)) router.history.push(row.link as string);
    };

    return (
        <Popover open={open} onOpenChange={setOpen}>
            <PushShellSync />
            <Tooltip>
                <TooltipTrigger asChild>
                    <PopoverTrigger asChild>
                        <Button variant="ghost" size="icon" aria-label="Notifikasi" className="relative">
                            <Bell className="size-4.5" aria-hidden />
                            {unread > 0 && (
                                <span
                                    data-testid="notification-badge"
                                    className="absolute -right-0.5 -top-0.5 grid min-w-4 place-items-center rounded-full bg-destructive px-1 text-[10px] font-bold leading-4 text-destructive-foreground"
                                >
                                    {unread > BADGE_MAX ? `${BADGE_MAX}+` : unread}
                                </span>
                            )}
                        </Button>
                    </PopoverTrigger>
                </TooltipTrigger>
                <TooltipContent>Notifikasi</TooltipContent>
            </Tooltip>
            <PopoverContent align="end" className="w-90 max-w-[calc(100vw-2rem)] p-0">
                <p className="border-b border-border px-3 py-2 text-sm font-semibold">Notifikasi</p>
                <NotificationList onSelect={select} />
                <PushDeviceControl />
            </PopoverContent>
        </Popover>
    );
}
