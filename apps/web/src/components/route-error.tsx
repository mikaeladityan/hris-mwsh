import { Link, useRouter, type ErrorComponentProps } from "@tanstack/react-router";
import { ApiClientError } from "@/lib/api-error";
import { Button } from "@/components/ui/button";
import { ShieldX, AlertTriangle, RefreshCw } from "lucide-react";

// Strip ANSI terminal color codes (leaked from backend/Prisma errors) and collapse
// runaway whitespace so technical errors render as readable text, not mojibake.
function cleanErrorMessage(raw: string): string {
    // eslint-disable-next-line no-control-regex
    const stripped = raw.replace(/\x1B\[[0-9;]*m/g, "").replace(/\s+/g, " ").trim();
    return stripped || "Terjadi kesalahan tak terduga.";
}

// 403 dari server function = ApiClientError.status — bedakan "no access" dari error generik
// `title` replaces the heading of a non-403 error. A caller that shows only a region of the page
// (TableLoadError) names the failure as data; the default names a page.
export function RouteError({ error, reset, title }: { error: unknown; reset?: () => void; title?: string }) {
    const forbidden = error instanceof ApiClientError && error.status === 403;
    const message = error instanceof Error ? cleanErrorMessage(error.message) : "Terjadi kesalahan tak terduga.";

    return (
        <div className="flex flex-col items-center justify-center gap-4 py-20 text-center">
            <div className="flex h-14 w-14 items-center justify-center rounded-full border border-border bg-muted">
                {forbidden ? (
                    <ShieldX className="h-6 w-6 text-muted-foreground" />
                ) : (
                    <AlertTriangle className="h-6 w-6 text-warning" />
                )}
            </div>
            <div className="space-y-1">
                <h2 className="text-lg font-bold tracking-tight">
                    {forbidden ? "Akses Ditolak" : (title ?? "Gagal Memuat Halaman")}
                </h2>
                {forbidden ? (
                    <p className="max-w-md text-sm text-muted-foreground">
                        Akun Anda tidak memiliki izin untuk membuka halaman ini. Hubungi administrator bila ini keliru.
                    </p>
                ) : (
                    <p className="max-h-40 max-w-md overflow-auto break-words rounded-md border border-border bg-muted/40 px-3 py-2 text-left text-xs leading-relaxed text-muted-foreground">
                        {message}
                    </p>
                )}
            </div>
            <div className="flex items-center gap-2">
                {!forbidden && reset && (
                    <Button variant="outline" size="sm" onClick={reset}>
                        <RefreshCw className="h-3.5 w-3.5" />
                        Coba Lagi
                    </Button>
                )}
                <Button asChild size="sm" variant={forbidden ? "outline" : "default"}>
                    <Link to="/">Kembali ke Beranda</Link>
                </Button>
            </div>
        </div>
    );
}

// Router default: the route `reset` only clears the error boundary and leaves a failed loader
// in place. `router.invalidate()` runs the loader again and resets the boundary.
export function DefaultRouteError({ error }: ErrorComponentProps) {
    const router = useRouter();
    return <RouteError error={error} reset={() => void router.invalidate()} />;
}
