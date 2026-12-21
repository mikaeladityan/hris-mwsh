import { clsx, type ClassValue } from "clsx";
import { twMerge } from "tailwind-merge";

export function cn(...inputs: ClassValue[]) {
    return twMerge(clsx(inputs));
}

export function ParseDate(data: Date | string) {
    return new Intl.DateTimeFormat("id-ID", {
        timeZone: "Asia/Jakarta",
        day: "2-digit",
        month: "short",
        year: "numeric",
        hour: "2-digit",
        minute: "2-digit",
    }).format(new Date(data));
}

/** A business date is a UTC calendar day: shows it as `dd/MM/yyyy` without a time zone shift. An invalid date shows a dash. */
export function formatCalendarDate(date: Date): string {
    if (Number.isNaN(date.getTime())) return "—";
    return date.toLocaleDateString("id-ID", { timeZone: "UTC", day: "2-digit", month: "2-digit", year: "numeric" });
}

export function formatWib(data: Date | string) {
    return `${ParseDate(data)} WIB`;
}

export function formatCurrency(
    value?: number | null,
    options?: {
        fallback?: string;
        minimumFractionDigits?: number;
        maximumFractionDigits?: number;
    },
) {
    if (value === null || value === undefined || Number.isNaN(value)) {
        return options?.fallback ?? "—";
    }

    const minDigits = options?.minimumFractionDigits ?? 0;
    const maxDigits = Math.max(minDigits, options?.maximumFractionDigits ?? minDigits);

    return new Intl.NumberFormat("id-ID", {
        style: "currency",
        currency: "IDR",
        minimumFractionDigits: minDigits,
        maximumFractionDigits: maxDigits,
    }).format(value);
}

export function formatNumber(value?: number | null) {
    if (value === null || value === undefined || Number.isNaN(value)) {
        return "—";
    }

    return new Intl.NumberFormat("id-ID", {
        minimumFractionDigits: 0,
        maximumFractionDigits: 0,
    }).format(value);
}

export function formatQuantity(value?: number | null, decimals = 2) {
    if (value === null || value === undefined || Number.isNaN(value)) {
        return "—";
    }

    return new Intl.NumberFormat("id-ID", {
        minimumFractionDigits: 0,
        maximumFractionDigits: decimals,
    }).format(value);
}

export function formatPercent(value?: number | null, decimals = 2) {
    if (value === null || value === undefined || Number.isNaN(value)) {
        return "–";
    }

    return `${new Intl.NumberFormat("id-ID", {
        minimumFractionDigits: decimals,
        maximumFractionDigits: decimals,
    }).format(value)}%`;
}

export * from "./password";

export function downloadBlob(blob: Blob, filename: string) {
    const url = URL.createObjectURL(blob);
    const a = document.createElement("a");
    a.href = url;
    a.download = filename;
    document.body.appendChild(a);
    a.click();
    a.remove();
    URL.revokeObjectURL(url);
}
