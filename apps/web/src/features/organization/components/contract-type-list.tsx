import { useMemo, useState } from "react";
import { Link } from "@tanstack/react-router";
import { useSetAtom } from "jotai";
import { ChevronLeft, Plus } from "lucide-react";
import { Can } from "@/components/auth/can";
import { usePageTitle } from "@/components/providers/page-title";
import { TableLoadError } from "@/components/table-load-error";
import { Button } from "@/components/ui/button";
import { Card, CardContent } from "@/components/ui/card";
import { ConfirmDialog } from "@/components/ui/dialog/dialog.confirm";
import { DataTable } from "@/components/ui/table/data";
import { TableSkeleton } from "@/components/ui/usage/table.skeleton";
import { usePermissions } from "@/features/auth/use.permissions";
import type { ResponseContractTypeDTO } from "@/lib/contract-types";
import { PERMISSIONS } from "@/shared/permissions";
import { errorAtom } from "@/shared/store";
import { useActionOrganization, useContractTypeLookup, useFormContractType } from "../use.organization";
import { contractTypeColumns } from "./contract-type-columns";
import { ContractTypePanel } from "./contract-type-panel";

// The lookup returns all types, active and inactive. A page holds up to 100 (the lookup maximum).
const LOOKUP_TAKE = 100;

/**
 * Data Master `Jenis Kontrak` at `/system-settings/master-data/contract-types` (organization/ui.md; DS-F02). The title
 * has the one primary action. The table lists every type. A row menu changes, deactivates, or deletes a type.
 * The panel, the toggle, and the delete need `master-data:manage` (O-AC22, O-AC23).
 */
export function ContractTypeList() {
    usePageTitle("Jenis Kontrak");
    const { has } = usePermissions();
    const setErr = useSetAtom(errorAtom);
    const types = useContractTypeLookup({ take: LOOKUP_TAKE });
    const { update } = useFormContractType();
    const { deleteContractType } = useActionOrganization();
    const [panel, setPanel] = useState<ResponseContractTypeDTO | "new" | null>(null);
    const [removeTarget, setRemoveTarget] = useState<ResponseContractTypeDTO | null>(null);
    const canManage = has(PERMISSIONS.masterData.manage);
    const items = types.data?.items ?? [];

    const columns = useMemo(
        () =>
            contractTypeColumns(
                canManage
                    ? {
                          onEdit: setPanel,
                          // A toggle has no form: a failed toggle shows as a toast.
                          onToggle: (row) =>
                              void update.mutateAsync({ id: row.id, body: { active: !row.active } }).catch((error: unknown) =>
                                  setErr({ message: error instanceof Error ? error.message : "Status gagal diubah. Coba lagi." }),
                              ),
                          onRemove: setRemoveTarget,
                      }
                    : null,
            ),
        // eslint-disable-next-line react-hooks/exhaustive-deps -- `update.mutateAsync` is stable
        [canManage, update.mutateAsync, setErr],
    );

    return (
        <div className="flex w-full flex-col gap-6">
            <div className="flex flex-col gap-1">
                <Link to="/system-settings" className="inline-flex w-fit items-center gap-1 text-xs font-medium text-muted-foreground hover:text-foreground">
                    <ChevronLeft aria-hidden className="size-4" /> Pengaturan
                </Link>
                <div className="flex items-center justify-between gap-2">
                    <h1 className="text-2xl font-bold tracking-tight md:text-[28px]">Jenis Kontrak</h1>
                    <Can perm={PERMISSIONS.masterData.manage}>
                        <Button type="button" onClick={() => setPanel("new")}>
                            <Plus aria-hidden className="size-4" /> Tambah Jenis Kontrak
                        </Button>
                    </Can>
                </div>
            </div>

            <Card className="rounded-md border-border shadow-none">
                <CardContent className="p-4 md:p-6">
                    {types.isError ? (
                        <TableLoadError object="jenis kontrak" onRetry={() => void types.refetch()} />
                    ) : types.isLoading ? (
                        <TableSkeleton />
                    ) : items.length === 0 ? (
                        <p className="py-10 text-center text-sm text-muted-foreground">Belum ada jenis kontrak.</p>
                    ) : (
                        <DataTable
                            tableId="contract-types"
                            columns={columns}
                            data={items}
                            getRowId={(row) => row.id}
                            page={1}
                            pageSize={items.length}
                            total={items.length}
                            showPagination={false}
                            onPageChange={() => undefined}
                            onPageSizeChange={() => undefined}
                        />
                    )}
                </CardContent>
            </Card>

            <ContractTypePanel target={panel} onClose={() => setPanel(null)} />
            {/* "Hapus <objek> <nama>?" (DS-O06). The dialog stays open when the delete fails; the hook shows the 409 toast (O-AC23). */}
            <ConfirmDialog
                open={removeTarget !== null}
                onOpenChange={(open) => !open && setRemoveTarget(null)}
                title={`Hapus Jenis Kontrak ${removeTarget?.name ?? ""}?`}
                description="Jenis kontrak yang dipakai kontrak tidak dapat dihapus. Untuk menyimpan riwayat, pilih Nonaktifkan."
                confirmLabel="Hapus"
                variant="destructive"
                onConfirm={async () => {
                    if (removeTarget) await deleteContractType.mutateAsync(removeTarget.id);
                }}
            />
        </div>
    );
}
