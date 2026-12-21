import { atom } from "jotai";
import type { ReactNode } from "react";

export interface ErrorState {
    message: string;
    details?: Array<{
        path?: string;
        message: string;
    }>;
}

export const errorAtom = atom<ErrorState>({
    message: "",
    details: [],
});

export const setErrorAtom = atom(null, (_get, set, error: ErrorState) => {
    set(errorAtom, error);
});

export interface NotificationState {
    title: string;
    message: string | ReactNode;
}

export const notificationAtom = atom<NotificationState>({
    title: "",
    message: "",
});

export const setNotificationAtom = atom(null, (_get, set, notification: NotificationState) => {
    set(notificationAtom, notification);
});

export type AuthErrorType = "UNAUTHORIZED" | "FORBIDDEN" | "NOT_FOUND" | null;

export const authErrorAtom = atom<AuthErrorType>(null);
