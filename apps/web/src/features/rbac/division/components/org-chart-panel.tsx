import { useMemo, useState } from "react";
import { AlertTriangle, Network } from "lucide-react";
import { Button } from "@/components/ui/button";
import { Card, CardContent } from "@/components/ui/card";
import { Skeleton } from "@/components/ui/skeleton";
import { useDebounce } from "@/shared/hooks";
import type { RbacAccess } from "@/features/rbac/rbac-access";
import { useRbacAccounts } from "@/features/rbac/account/use.account";
import { collapsibleIds, filterTree, toChartNodes, toggleCollapsed } from "../division-tree";
import { useDivisionTree } from "../use.division";
import { DivisionCreateDialog } from "./division-create-dialog";
import { DivisionSheet } from "./division-sheet";
import { HiddenDivisionList } from "./hidden-division-list";
import { OrgChartCanvas } from "./org-chart-canvas";
import type { OrgChartNodeHandlers } from "./org-chart-node";
import { OrgChartToolbar } from "./org-chart-toolbar";
import { OrgTreeList } from "./org-tree-list";
import { RoleSheet } from "@/features/rbac/role/components/role-sheet";

export type OrgSelection = { kind: "division"; id: string } | { kind: "role"; id: string } | null;

const NO_IDS: ReadonlySet<string> = new Set();

export function OrgChartPanel({ access }: { access: RbacAccess }) {
    const { tree, isLoading, isError, refetch } = useDivisionTree();
    const [search, setSearch] = useState("");
    const term = useDebounce(search.trim(), 300);
    const [collapsed, setCollapsed] = useState<Set<string>>(() => new Set());
    const [selection, setSelection] = useState<OrgSelection>(null);
    const [createRootOpen, setCreateRootOpen] = useState(false);

    // Account search (account:assign only) adds the Roles of matching accounts to the search result.
    const accountSearch = useRbacAccounts({ search: term || undefined, page: 1, take: 20 }, access.canAssignAccount && term.length >= 2);
    const accountItems = accountSearch.data?.items;
    const accountRoleIds = useMemo(() => new Set((accountItems ?? []).map((account) => account.role.id)), [accountItems]);
    const match = useMemo(() => filterTree(tree, term, accountRoleIds), [tree, term, accountRoleIds]);
    const nodes = useMemo(() => toChartNodes(match.nodes, term ? NO_IDS : collapsed), [collapsed, match.nodes, term]);

    const handlers: OrgChartNodeHandlers = {
        matchedDivisionIds: match.divisionIds,
        matchedRoleIds: match.roleIds,
        selectedId: selection?.id ?? null,
        onToggle: (id) => setCollapsed((current) => toggleCollapsed(current, id)),
        onSelectDivision: (id) => setSelection({ kind: "division", id }),
        onSelectRole: (id) => setSelection({ kind: "role", id }),
    };
    const allCollapsed = collapsed.size > 0;

    return (
        <Card className="rounded-md border-border shadow-none">
            <CardContent className="flex flex-col gap-3 p-4 md:p-6">
                <OrgChartToolbar
                    search={search}
                    onSearchChange={setSearch}
                    canSearchAccounts={access.canAssignAccount}
                    allCollapsed={allCollapsed}
                    collapseDisabled={term !== "" || tree.length === 0}
                    onToggleCollapseAll={() => setCollapsed(allCollapsed ? new Set() : collapsibleIds(tree))}
                    onCreateRoot={() => setCreateRootOpen(true)}
                />
                {access.needsCompanyAll ? (
                    <p role="note" className="rounded-md border border-info/25 bg-info/10 px-3 py-2 text-xs text-foreground">
                        Perubahan struktur dan hak akses berlaku untuk semua perusahaan. Hubungi administrator grup.
                    </p>
                ) : access.chartReadOnly && (
                    <p className="rounded-md border border-info/25 bg-info/10 px-3 py-2 text-xs text-foreground">
                        Mode lihat. Anda bisa membuka divisi dan jabatan
                        {access.canAssignAccount ? ", serta memindahkan akun ke jabatan," : ""} tetapi tidak bisa mengubah struktur.
                    </p>
                )}

                {isError ? (
                    <div className="flex flex-col items-center gap-2 rounded-md border border-dashed border-border py-12 text-center text-sm text-muted-foreground">
                        <AlertTriangle className="size-6 text-destructive" aria-hidden />
                        <p className="font-semibold text-foreground">Bagan belum bisa dimuat</p>
                        <Button type="button" variant="outline" size="sm" onClick={() => void refetch()}>Coba lagi</Button>
                    </div>
                ) : isLoading ? (
                    <Skeleton role="status" aria-label="Memuat bagan" className="h-[420px] w-full rounded-md" />
                ) : tree.length === 0 ? (
                    <div className="flex flex-col items-center gap-2 rounded-md border border-dashed border-border py-12 text-center text-sm text-muted-foreground">
                        <Network className="size-6" aria-hidden />
                        <p className="font-semibold text-foreground">Belum ada divisi</p>
                        <p className="text-xs">Tambahkan divisi puncak untuk mulai menyusun bagan.</p>
                    </div>
                ) : nodes.length === 0 ? (
                    <p className="rounded-md border border-dashed border-border py-12 text-center text-sm text-muted-foreground">
                        Tidak ada divisi, jabatan, atau akun yang cocok dengan “{term}”.
                    </p>
                ) : (
                    <>
                        <div className="hidden md:block">
                            <OrgChartCanvas nodes={nodes} {...handlers} />
                        </div>
                        <div className="md:hidden">
                            <OrgTreeList nodes={nodes} {...handlers} />
                        </div>
                    </>
                )}

                <HiddenDivisionList canManage={access.canManageDivision} />

                <DivisionSheet
                    tree={tree}
                    divisionId={selection?.kind === "division" ? selection.id : null}
                    onClose={() => setSelection(null)}
                    onSelectRole={(id) => setSelection({ kind: "role", id })}
                />
                <RoleSheet
                    tree={tree}
                    roleId={selection?.kind === "role" ? selection.id : null}
                    onClose={() => setSelection(null)}
                />
                <DivisionCreateDialog open={createRootOpen} onOpenChange={setCreateRootOpen} parent={null} />
            </CardContent>
        </Card>
    );
}
