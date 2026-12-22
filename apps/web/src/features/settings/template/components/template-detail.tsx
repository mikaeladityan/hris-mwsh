import { useMemo, useState } from "react";
import { Link } from "@tanstack/react-router";
import type { ColumnDef } from "@tanstack/react-table";
import { ChevronLeft } from "lucide-react";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Skeleton } from "@/components/ui/skeleton";
import { StatusPill } from "@/components/ui/status-pill";
import { DataTable } from "@/components/ui/table/data";
import { TableSkeleton } from "@/components/ui/usage/table.skeleton";
import { Can } from "@/components/auth/can";
import { usePermissions } from "@/features/auth/use.permissions";
import type { ResponseSettingsTemplateVersionListDTO } from "@/lib/contract-types";
import { cn, formatCalendarDate } from "@/lib/utils";
import { PERMISSIONS } from "@/shared/permissions";
import { FeedEmpty, FeedError } from "@/features/settings/components/feed-state";
import { feedRows } from "@/features/settings/settings-feed";
import { VERSION_STATUS_LABELS, VERSION_STATUS_STYLES } from "@/features/settings/parameter/parameter.labels";
import { TEMPLATE_KIND_LABELS } from "../template.labels";
import { useTemplateDetail, useTemplateVersions } from "../use.template";
import { TemplateVersionPanel } from "./template-version-panel";

type ResponseSettingsTemplateVersionDTO = ResponseSettingsTemplateVersionListDTO["items"][number];

const noop = () => undefined;
const dateOf = (value: string) => formatCalendarDate(new Date(value));

interface ColumnOptions {
    selectedId: string | undefined;
    onSelect: (version: ResponseSettingsTemplateVersionDTO) => void;
}

/** Versi table (`ui.md` → Detail). The title chooses the version whose body shows below. */
function versionColumns({ selectedId, onSelect }: ColumnOptions): ColumnDef<ResponseSettingsTemplateVersionDTO>[] {
    return [
        { id: "effective_from", header: "Berlaku Mulai", cell: ({ row }) => <span className="tabular-nums">{dateOf(row.original.effective_from)}</span> },
        {
            id: "effective_to",
            header: "Berlaku Sampai",
            cell: ({ row }) => <span className="tabular-nums">{row.original.effective_to ? dateOf(row.original.effective_to) : "Tanpa batas"}</span>,
        },
        {
            id: "status",
            header: "Status",
            cell: ({ row }) => (
                <div className="flex flex-wrap items-center gap-1.5">
                    <StatusPill className={VERSION_STATUS_STYLES[row.original.status]}>{VERSION_STATUS_LABELS[row.original.status]}</StatusPill>
                    {row.original.pending_change_id && (
                        <Badge variant="secondary" asChild>
                            <Link to="/system-settings/approvals/$changeId" params={{ changeId: row.original.pending_change_id }}>
                                Menunggu persetujuan
                            </Link>
                        </Badge>
                    )}
                </div>
            ),
        },
        {
            id: "title",
            header: "Judul",
            cell: ({ row }) => (
                <Button
                    type="button"
                    variant="link"
                    aria-pressed={row.original.id === selectedId}
                    onClick={() => onSelect(row.original)}
                    className={cn("h-auto p-0 font-bold", row.original.id === selectedId && "underline")}
                >
                    {row.original.title}
                </Button>
            ),
        },
        { id: "created_by", header: "Diubah Oleh", cell: ({ row }) => <span>{row.original.created_by?.name ?? "—"}</span> },
    ];
}

/** Template detail (`ui.md` → Detail): object page in display mode; the version form is a side panel. */
export function TemplateDetail({ templateKey }: { templateKey: string }) {
    const detail = useTemplateDetail(templateKey);
    const versions = useTemplateVersions(templateKey);
    const { has } = usePermissions();
    const [panelOpen, setPanelOpen] = useState(false);
    const [chosenId, setChosenId] = useState<string | undefined>(undefined);
    const { rows, total } = feedRows(versions.data);
    const selected = rows.find((row) => row.id === chosenId) ?? rows[0];
    const columns = useMemo(() => versionColumns({ selectedId: selected?.id, onSelect: (version) => setChosenId(version.id) }), [selected?.id]);

    if (detail.isLoading) return <Skeleton className="h-64 w-full" />;
    if (detail.isError || !detail.data) {
        return <FeedError message="Template gagal dimuat." onRetry={() => void detail.refetch()} />;
    }
    const template = detail.data;
    // A template is global (BR27): a new version needs `settings:manage` and `company:access:all`.
    const canManage = has(PERMISSIONS.settings.manage) && has(PERMISSIONS.company.accessAll);

    return (
        <div className="flex w-full flex-col gap-5">
            <header className="flex flex-col gap-3">
                <Link to="/system-settings/templates" className="inline-flex w-fit items-center gap-1 text-sm text-muted-foreground hover:text-foreground">
                    <ChevronLeft aria-hidden className="size-4" />
                    Template
                </Link>
                <div className="flex flex-wrap items-center justify-between gap-3">
                    <div className="flex flex-wrap items-center gap-2">
                        <h2 className="text-xl font-bold tracking-tight text-foreground">
                            <span className="font-mono">{template.key}</span>
                        </h2>
                        <Badge variant="outline">{TEMPLATE_KIND_LABELS[template.kind]}</Badge>
                    </div>
                    <Can allOf={[PERMISSIONS.settings.manage, PERMISSIONS.company.accessAll]}>
                        <Button type="button" onClick={() => setPanelOpen(true)}>
                            + Tambah Versi
                        </Button>
                    </Can>
                </div>
                <p className="text-sm text-muted-foreground">{template.name}</p>
            </header>

            <section aria-labelledby="template-versions-heading" className="flex flex-col gap-3">
                <h3 id="template-versions-heading" className="text-sm font-semibold text-foreground">
                    Versi
                </h3>
                {versions.isLoading ? (
                    <TableSkeleton />
                ) : versions.isError ? (
                    <FeedError message="Versi gagal dimuat." onRetry={() => void versions.refetch()} />
                ) : total === 0 ? (
                    <FeedEmpty
                        title="Belum ada versi"
                        hint="Tambahkan versi pertama untuk template ini."
                        action={
                            canManage ? (
                                <Button type="button" size="sm" onClick={() => setPanelOpen(true)}>
                                    + Tambah Versi
                                </Button>
                            ) : undefined
                        }
                    />
                ) : (
                    <DataTable
                        tableId="settings-template-versions"
                        columns={columns}
                        data={rows}
                        page={1}
                        pageSize={Math.max(rows.length, 1)}
                        total={total}
                        onPageChange={noop}
                        onPageSizeChange={noop}
                        showPagination={false}
                        persistState={false}
                        loadMore={{
                            total,
                            hasNextPage: versions.hasNextPage,
                            isFetchingNextPage: versions.isFetchingNextPage,
                            onLoadMore: () => void versions.fetchNextPage(),
                        }}
                    />
                )}
            </section>

            {selected && (
                <section aria-labelledby="template-body-heading" className="flex flex-col gap-2">
                    <h3 id="template-body-heading" className="text-sm font-semibold text-foreground">
                        Isi versi terpilih
                    </h3>
                    {/* Plain text only (AB10): React escapes the string, and the style keeps its line breaks. */}
                    <p className="whitespace-pre-wrap break-words rounded-md border border-border bg-card p-4 text-sm text-foreground">{selected.body}</p>
                </section>
            )}

            {canManage && <TemplateVersionPanel template={template} open={panelOpen} onOpenChange={setPanelOpen} />}
        </div>
    );
}
