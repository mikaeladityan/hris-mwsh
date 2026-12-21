// components/providers/notification-toast-provider.tsx

import { useEffect } from "react";
import { useAtomValue } from "jotai";
import { toast } from "sonner";
import { notificationAtom } from "@/shared/store";

export function NotificationToastProvider() {
    const notification = useAtomValue(notificationAtom);

    useEffect(() => {
        if (!notification?.message) return;

        toast.success(notification.title, {
            duration: 4000,
            description: notification.message ? (
                <div className="text-xs text-foreground font-medium">{notification.message}</div>
            ) : undefined,
        });
    }, [notification]);

    return null;
}
