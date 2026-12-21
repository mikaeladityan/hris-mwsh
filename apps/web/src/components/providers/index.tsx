import type { ReactNode } from "react";
import { Provider as JotaiProvider } from "jotai";
import { jotaiStore } from "@/lib/store";
import { Toaster } from "@/components/ui/sonner";
import { ErrorToastProvider } from "./error";
import { NotificationToastProvider } from "./notification";
import { PageTitleProvider } from "./page-title";

export function RootProvider({ children }: { children: ReactNode }) {
    return (
        <JotaiProvider store={jotaiStore}>
            <PageTitleProvider>
                {children}
            </PageTitleProvider>
            <ErrorToastProvider />
            <NotificationToastProvider />
            <Toaster position="top-right" richColors closeButton />
        </JotaiProvider>
    );
}
