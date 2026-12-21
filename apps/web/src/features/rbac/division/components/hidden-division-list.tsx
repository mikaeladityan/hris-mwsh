import { Eye, EyeOff } from "lucide-react";
import { Button } from "@/components/ui/button";
import { ConfirmDialog } from "@/components/ui/dialog/dialog.confirm";
import { formatWib } from "@/lib/utils";
import { useActionDivision, useHiddenDivisions } from "../use.division";

type Props = {
    /** system:division:manage (or a system account). Without it the section renders nothing and sends no request. */
    canManage: boolean;
};

/** Hidden Divisions with a "Tampilkan" action (#114). The API still checks the permission and the parent rule. */
export function HiddenDivisionList({ canManage }: Props) {
    const { items, isLoading, isError, refetch } = useHiddenDivisions(canManage);
    const { show } = useActionDivision();
    if (!canManage) return null;

    return (
        <section aria-labelledby="hidden-divisions-title" className="flex flex-col gap-2 rounded-md border border-border p-3">
            <h3 id="hidden-divisions-title" className="flex items-center gap-2 text-sm font-semibold text-foreground">
                <EyeOff className="size-4 text-muted-foreground" aria-hidden />
                Divisi tersembunyi
            </h3>
            {isError ? (
                <div className="flex items-center justify-between gap-2 text-xs text-muted-foreground">
                    <span>Daftar Divisi tersembunyi belum bisa dimuat.</span>
                    <Button type="button" variant="outline" size="sm" onClick={() => void refetch()}>Coba lagi</Button>
                </div>
            ) : isLoading ? (
                <p role="status" className="text-xs text-muted-foreground">Memuat Divisi tersembunyi…</p>
            ) : items.length === 0 ? (
                <p className="text-xs text-muted-foreground">Tidak ada Divisi tersembunyi</p>
            ) : (
                <ul className="flex flex-col divide-y divide-border">
                    {items.map((division) => (
                        <li key={division.id} className="flex items-center justify-between gap-3 py-2">
                            <div className="min-w-0">
                                <p className="truncate text-sm font-medium text-foreground">{division.name}</p>
                                {division.deleted_at && (
                                    <p className="text-xs text-muted-foreground">Disembunyikan {formatWib(division.deleted_at)}</p>
                                )}
                            </div>
                            <ConfirmDialog
                                title="Tampilkan Divisi"
                                description={`Tampilkan lagi divisi "${division.name}"? Divisi kembali ke bagan dan ke pilihan jabatan.`}
                                confirmLabel="Tampilkan"
                                isPending={show.isPending}
                                onConfirm={async () => { await show.mutateAsync(division.id); }}
                                trigger={
                                    <Button type="button" variant="outline" size="sm" aria-label={`Tampilkan ${division.name}`}>
                                        <Eye className="size-4" aria-hidden />
                                        Tampilkan
                                    </Button>
                                }
                            />
                        </li>
                    ))}
                </ul>
            )}
        </section>
    );
}
