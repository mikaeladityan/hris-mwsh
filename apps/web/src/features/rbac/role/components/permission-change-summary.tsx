export function PermissionChangeSummary({ added, removed }: {
    added: readonly string[];
    removed: readonly string[];
}) {
    return (
        <aside aria-label="Ringkasan perubahan" className="space-y-2 text-xs">
            <div className="flex flex-wrap items-center justify-between gap-2">
                <p className="font-semibold text-foreground">{added.length || removed.length ? "Perubahan belum disimpan" : "Belum ada perubahan"}</p>
                <div className="flex items-center gap-2 tabular-nums">
                    <span className="rounded-md border border-success/25 bg-success/10 px-2 py-1 text-success">+{added.length} ditambahkan</span>
                    <span className="rounded-md border border-destructive/25 bg-destructive/10 px-2 py-1 text-destructive">−{removed.length} dicabut</span>
                </div>
            </div>
        </aside>
    );
}
