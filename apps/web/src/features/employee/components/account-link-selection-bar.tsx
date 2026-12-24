import { useState } from "react";
import { useNavigate } from "@tanstack/react-router";
import { ChevronDown } from "lucide-react";
import { useAtomValue, useSetAtom } from "jotai";
import { Alert, AlertDescription } from "@/components/ui/alert";
import { Button } from "@/components/ui/button";
import { DropdownMenu, DropdownMenuContent, DropdownMenuItem, DropdownMenuTrigger } from "@/components/ui/dropdown-menu";
import { currentUserAtom } from "@/features/auth/auth.store";
import { errorAtom } from "@/shared/store";
import { accountLinkRunAtom, isBulkRefused } from "../account-link-run";
import type { useAccountLinkSelection } from "../use.employee-account-link-selection";
import {
    useActionAccountLinkBulk,
    useActionAccountLinkPreview,
    useActionAccountLinkSelection,
    type useEmployeeTableState,
} from "../use.employee";
import { AccountLinkBulkDialog } from "./account-link-bulk-dialog";

type Props = {
    table: ReturnType<typeof useEmployeeTableState>;
    selection: ReturnType<typeof useAccountLinkSelection>;
};

/**
 * The bar above the list for `employee:manage` (AA-AC19). The caller renders it only for a manager.
 * Flow: pick rows → "Aksi" → confirm with a preview of the exact ids → the run → the result page.
 * An unknown outcome never retries: a link may exist already and cannot be read again (AA-AC21).
 */
export function AccountLinkSelectionBar({ table, selection }: Props) {
    const navigate = useNavigate();
    const user = useAtomValue(currentUserAtom);
    const setError = useSetAtom(errorAtom);
    const setRun = useSetAtom(accountLinkRunAtom);
    const pickAll = useActionAccountLinkSelection();
    const preview = useActionAccountLinkPreview();
    const bulk = useActionAccountLinkBulk();
    const [runIds, setRunIds] = useState<string[] | null>(null);
    const [unknownOutcome, setUnknownOutcome] = useState(false);

    const { page: _page, take: _take, ...filters } = table.queryParams;

    const selectAllMatches = async () => {
        try {
            const { ids, total, capped } = await pickAll.mutateAsync(filters);
            selection.selectMany(ids, capped ? total : undefined);
        } catch {
            setError({ message: "Pilihan belum bisa dibuat. Coba lagi." });
        }
    };

    const openConfirm = () => {
        const ids = selection.ids;
        setRunIds(ids);
        setUnknownOutcome(false);
        preview.reset();
        preview.mutate(ids);
    };

    const closeConfirm = () => setRunIds(null);

    const confirm = async () => {
        if (!runIds || !user) return;
        try {
            const result = await bulk.mutateAsync(runIds);
            setRun({ accountId: user.id, result });
            selection.clear();
            setRunIds(null);
            await navigate({ to: "/employee/account-links/result" });
        } catch (failure) {
            if (isBulkRefused(failure)) {
                setError({ message: "Tautan tidak dapat dibuat. Coba lagi." });
                return;
            }
            // Unknown outcome: some links may exist. Close, clear, and send the user to the list of live links.
            selection.clear();
            setRunIds(null);
            setUnknownOutcome(true);
        }
    };

    return (
        <div className="space-y-3">
            <div className="flex flex-wrap items-center gap-2">
                {selection.count > 0 && <span className="text-sm font-medium">{selection.count} dipilih</span>}
                <Button variant="outline" size="sm" onClick={() => void selectAllMatches()} disabled={pickAll.isPending}>
                    Pilih semua hasil filter
                </Button>
                {selection.count > 0 && (
                    <Button variant="ghost" size="sm" onClick={selection.clear}>
                        Hapus Pilihan
                    </Button>
                )}
                <DropdownMenu>
                    <DropdownMenuTrigger asChild>
                        <Button size="sm" disabled={selection.count === 0}>
                            Aksi <ChevronDown aria-hidden className="size-4" />
                        </Button>
                    </DropdownMenuTrigger>
                    <DropdownMenuContent align="start">
                        <DropdownMenuItem onSelect={openConfirm}>Buat Tautan Akun</DropdownMenuItem>
                    </DropdownMenuContent>
                </DropdownMenu>
            </div>
            {selection.cappedTotal !== null && (
                <p className="text-xs text-muted-foreground">
                    {selection.count} dari {selection.cappedTotal} karyawan dipilih. Maksimal 200 karyawan per proses.
                </p>
            )}
            {unknownOutcome && (
                <Alert variant="warning">
                    <AlertDescription className="flex flex-wrap items-center gap-2">
                        <span>
                            Hasil belum diketahui. Sebagian tautan mungkin sudah dibuat dan tidak dapat dibaca lagi. Buka filter Status Akun &gt; Tautan Berlaku, lalu buat ulang tautan yang belum terkirim.
                        </span>
                        <Button
                            variant="outline"
                            size="sm"
                            onClick={() => {
                                table.setAccountState("LINK_LIVE");
                                setUnknownOutcome(false);
                            }}
                        >
                            Lihat Tautan Berlaku
                        </Button>
                    </AlertDescription>
                </Alert>
            )}
            <AccountLinkBulkDialog
                open={runIds !== null}
                selected={runIds?.length ?? 0}
                eligible={preview.data?.eligible ?? null}
                previewFailed={preview.isError}
                pending={bulk.isPending}
                onConfirm={() => void confirm()}
                onCancel={closeConfirm}
            />
        </div>
    );
}
