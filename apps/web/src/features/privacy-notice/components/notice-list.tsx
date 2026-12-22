import { Link } from "@tanstack/react-router";
import type { ColumnDef } from "@tanstack/react-table";
import { FilterX, Plus, Search } from "lucide-react";
import { Can } from "@/components/auth/can";
import { usePageTitle } from "@/components/providers/page-title";
import { TableLoadError } from "@/components/table-load-error";
import { Button } from "@/components/ui/button";
import { Card, CardContent } from "@/components/ui/card";
import { SelectFilter, type Option } from "@/components/ui/form/select";
import { Input } from "@/components/ui/input";
import { StatusPill } from "@/components/ui/status-pill";
import { DataTable } from "@/components/ui/table/data";
import { Tabs, TabsContent, TabsList, TabsTrigger } from "@/components/ui/tabs";
import { TableSkeleton } from "@/components/ui/usage/table.skeleton";
import { usePermissions } from "@/features/auth/use.permissions";
import { useLookupCompanies } from "@/features/settings/lookup/use.lookup";
import type { ResponsePrivacyNoticeVersionListItemDTO, Schema } from "@/lib/contract-types";
import { formatWib } from "@/lib/utils";
import { PERMISSIONS } from "@/shared/permissions";
import {
    DRAFT_NUMBER_LABEL,
    MATERIAL_LABELS,
    NOTICE_SCOPE_EMPTY,
    NOTICE_SCOPE_LABELS,
    NOTICE_STATUS_LABELS,
    NOTICE_STATUS_STYLES,
    REVIEW_KEYS,
} from "../privacy-notice.labels";
import { PRIVACY_NOTICE_LIST_TAKE, usePrivacyNoticeList, usePrivacyNoticeTableState } from "../use.privacy-notice";

type Scope = Schema<"PrivacyNoticeScope">;
const SCOPES: Scope[] = ["all", "waiting_me"];
const EMPTY = "—";
const plainHeader = (label: string) => <span className="text-[9px] font-black uppercase">{label}</span>;
const STATUS_OPTIONS: Option[] = (Object.keys(NOTICE_STATUS_LABELS) as Schema<"PrivacyNoticeStatus">[]).map((value) => ({
    value,
    label: NOTICE_STATUS_LABELS[value],
}));

/** Columns of `/privacy-notice` (ui.md): the version first and bold (DS-G02), a never-submitted draft shows "Draf" (BR1, P-AC1). */
const COLUMNS: ColumnDef<ResponsePrivacyNoticeVersionListItemDTO>[] = [
    {
        id: "version_no",
        meta: { label: "Versi" },
        header: () => plainHeader("Versi"),
        cell: ({ row }) => (
            <Link to="/privacy-notice/$id" params={{ id: row.original.id }} className="text-sm font-bold tabular-nums text-foreground hover:underline">
                {row.original.version_no ?? DRAFT_NUMBER_LABEL}
            </Link>
        ),
    },
    { id: "title", meta: { label: "Judul" }, header: () => plainHeader("Judul"), cell: ({ row }) => <span className="text-sm text-foreground">{row.original.title}</span> },
    {
        id: "status",
        meta: { label: "Status" },
        header: () => plainHeader("Status"),
        cell: ({ row }) => <StatusPill className={NOTICE_STATUS_STYLES[row.original.status]}>{NOTICE_STATUS_LABELS[row.original.status]}</StatusPill>,
    },
    {
        id: "material",
        meta: { label: "Material" },
        header: () => plainHeader("Material"),
        cell: ({ row }) => <span className="text-sm text-foreground">{row.original.material === null ? EMPTY : MATERIAL_LABELS[String(row.original.material) as "true" | "false"]}</span>,
    },
    {
        id: "companies",
        meta: { label: "Perusahaan" },
        header: () => plainHeader("Perusahaan"),
        cell: ({ row }) => <span className="text-sm text-foreground">{row.original.companies.map((company) => company.name).join(", ") || EMPTY}</span>,
    },
    {
        id: "current_step",
        meta: { label: "Langkah" },
        header: () => plainHeader("Langkah"),
        cell: ({ row }) => <span className="text-sm tabular-nums text-foreground">{row.original.current_step ?? EMPTY}</span>,
    },
    {
        id: "published_at",
        meta: { label: "Dipublikasikan" },
        header: () => plainHeader("Dipublikasikan"),
        cell: ({ row }) => <span className="text-sm tabular-nums text-foreground">{row.original.published_at ? formatWib(row.original.published_at) : EMPTY}</span>,
    },
    {
        id: "ack",
        meta: { label: "Pengakuan" },
        header: () => plainHeader("Pengakuan"),
        cell: ({ row }) => (
            <span className="text-sm tabular-nums text-foreground">
                {row.original.audience_count === null ? EMPTY : `${row.original.ack_count} / ${row.original.audience_count}`}
            </span>
        ),
    },
];

const AddButton = () => (
    <Can perm={PERMISSIONS.privacyNotice.manage}>
        <Button asChild>
            <Link to="/privacy-notice/new">
                <Plus aria-hidden className="size-4" /> Buat Versi
            </Link>
        </Button>
    </Can>
);

/**
 * `/privacy-notice`: list report, paged, 20 rows (privacy-notice/ui.md; DS-F02). Tabs Semua and Menunggu Saya (with its
 * count), then the filter row and the table. Tab, search, filters, and page live in the URL (FD04).
 */
export function NoticeList() {
    usePageTitle("Pemberitahuan Privasi");
    const table = usePrivacyNoticeTableState();
    // The tab "Menunggu Saya" shows only to a holder of a review key (ui.md → Elements). Without a key, a `scope`
    // in the URL falls back to "Semua", also in the request.
    const showWaiting = usePermissions().hasAny(REVIEW_KEYS);
    const scopes = showWaiting ? SCOPES : SCOPES.filter((scope) => scope !== "waiting_me");
    const activeScope = scopes.includes(table.scope as Scope) ? (table.scope as Scope) : "all";
    const list = usePrivacyNoticeList({ ...table.queryParams, scope: activeScope });
    const companies = useLookupCompanies({});
    const items = list.data?.items ?? [];
    const { status, company_id } = table.queryParams;
    const hasFilter = Boolean(table.search || status || company_id);
    const reset = () => {
        table.setSearch("");
        table.setStatus(undefined);
        table.setCompany(undefined);
    };

    return (
        <div className="flex w-full flex-col gap-6">
            <div className="flex items-center justify-between gap-2">
                <h1 className="text-2xl font-bold tracking-tight md:text-[28px]">Pemberitahuan Privasi</h1>
                <AddButton />
            </div>

            <Tabs value={activeScope} onValueChange={(next) => void table.setScope(next as Scope)}>
                <TabsList>
                    {scopes.map((scope) => (
                        <TabsTrigger key={scope} value={scope}>
                            {NOTICE_SCOPE_LABELS[scope]}
                            {scope === "waiting_me" && list.data ? ` (${list.data.counts.waiting_me})` : ""}
                        </TabsTrigger>
                    ))}
                </TabsList>
                {scopes.map((scope) => (
                    <TabsContent key={scope} value={scope}>
                        <Card className="mt-4 rounded-md border-border shadow-none">
                            <CardContent className="space-y-4 p-4 md:p-6">
                                <div className="space-y-3 rounded-md border border-border bg-muted/50 p-4">
                                    <div className="grid grid-cols-2 gap-2 md:grid-cols-[1fr_auto_auto_auto] md:items-center">
                                        <div className="relative col-span-2 md:col-span-1">
                                            <Search aria-hidden className="absolute left-3 top-1/2 size-4 -translate-y-1/2 text-muted-foreground" />
                                            <Input
                                                aria-label="Cari judul"
                                                placeholder="Cari judul"
                                                value={table.search}
                                                onChange={(event) => table.setSearch(event.target.value)}
                                                maxLength={200}
                                                className="h-9 bg-card pl-9 text-xs font-medium"
                                            />
                                        </div>
                                        <SelectFilter
                                            aria-label="Status"
                                            value={status ?? null}
                                            onChange={(value) => table.setStatus(value as Schema<"PrivacyNoticeStatus">)}
                                            onReset={() => table.setStatus(undefined)}
                                            options={STATUS_OPTIONS}
                                            placeholder="Semua Status"
                                            className="min-w-[150px]"
                                        />
                                        <SelectFilter
                                            aria-label="Perusahaan"
                                            value={company_id ?? null}
                                            onChange={(value) => table.setCompany(String(value))}
                                            onReset={() => table.setCompany(undefined)}
                                            options={(companies.data?.pages.flatMap((page) => page.items) ?? []).map((item) => ({ value: item.id, label: item.name }))}
                                            isLoading={companies.isLoading}
                                            canSearching
                                            placeholder="Semua Perusahaan"
                                            className="min-w-[150px]"
                                        />
                                        {hasFilter && (
                                            <Button variant="ghost" size="sm" onClick={reset} className="h-9 px-3 font-bold text-muted-foreground hover:text-foreground">
                                                <FilterX aria-hidden className="mr-2 size-4" /> Reset
                                            </Button>
                                        )}
                                    </div>
                                </div>

                                <div className="border-t border-border pt-4">
                                    {list.isError ? (
                                        <TableLoadError object="pemberitahuan privasi" onRetry={() => void list.refetch()} />
                                    ) : list.isLoading ? (
                                        <TableSkeleton />
                                    ) : !list.isFetching && items.length === 0 ? (
                                        <p className="py-10 text-center text-sm text-muted-foreground">
                                            {hasFilter ? "Tidak ada versi yang cocok. Ubah pencarian atau filter." : NOTICE_SCOPE_EMPTY[scope]}
                                        </p>
                                    ) : (
                                        <DataTable
                                            tableId="privacy-notice-list"
                                            columns={COLUMNS}
                                            data={items}
                                            getRowId={(row) => row.id}
                                            page={table.page}
                                            pageSize={table.take}
                                            total={list.data?.total ?? 0}
                                            pageLength={[PRIVACY_NOTICE_LIST_TAKE]}
                                            onPageChange={table.setPage}
                                            onPageSizeChange={() => undefined}
                                        />
                                    )}
                                </div>
                            </CardContent>
                        </Card>
                    </TabsContent>
                ))}
            </Tabs>
        </div>
    );
}
