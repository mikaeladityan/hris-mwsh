import { useMemo, useState } from "react";
import { Link } from "@tanstack/react-router";
import { ChevronLeft } from "lucide-react";
import { Button } from "@/components/ui/button";
import { Skeleton } from "@/components/ui/skeleton";
import { DataTable } from "@/components/ui/table/data";
import { TableSkeleton } from "@/components/ui/usage/table.skeleton";
import { Can } from "@/components/auth/can";
import { usePermissions } from "@/features/auth/use.permissions";
import { PERMISSIONS } from "@/shared/permissions";
import { FeedEmpty, FeedError } from "@/features/settings/components/feed-state";
import { feedRows } from "@/features/settings/settings-feed";
import { useWorkflowDetail, useWorkflowVersionDetail, useWorkflowVersions } from "../use.workflow";
import { workflowStepColumns, workflowVersionColumns } from "./workflow-version-columns";

const noop = () => undefined;

/** Workflow detail (`ui.md` → Detail): object page in display mode. A version list, and the steps of the selected version. */
export function WorkflowDetail({ workflowKey }: { workflowKey: string }) {
    const detail = useWorkflowDetail(workflowKey);

    if (detail.isLoading) return <Skeleton className="h-64 w-full" />;
    if (detail.isError || !detail.data) {
        return <FeedError message="Workflow gagal dimuat." onRetry={() => void detail.refetch()} />;
    }
    return (
        <div className="flex w-full flex-col gap-5">
            <header className="flex flex-col gap-3">
                <Link to="/system-settings/workflows" className="inline-flex w-fit items-center gap-1 text-sm text-muted-foreground hover:text-foreground">
                    <ChevronLeft aria-hidden className="size-4" />
                    Workflow
                </Link>
                <div className="flex flex-wrap items-center justify-between gap-3">
                    <h2 className="text-xl font-bold tracking-tight text-foreground">
                        <span className="font-mono">{detail.data.key}</span>
                    </h2>
                    <Can perm={PERMISSIONS.settings.manage}>
                        <Button asChild>
                            <Link to="/system-settings/workflows/$key/versions/new" params={{ key: detail.data.key }}>
                                + Tambah Versi
                            </Link>
                        </Button>
                    </Can>
                </div>
                <p className="text-sm text-muted-foreground">{detail.data.name}</p>
            </header>
            <VersionsSection workflowKey={detail.data.key} />
        </div>
    );
}

function VersionsSection({ workflowKey }: { workflowKey: string }) {
    const { has } = usePermissions();
    const versions = useWorkflowVersions(workflowKey, {});
    const { rows, total } = feedRows(versions.data);
    const [chosenId, setChosenId] = useState<string | undefined>(undefined);
    const selectedId = chosenId && rows.some((row) => row.id === chosenId) ? chosenId : rows[0]?.id;

    const columns = useMemo(
        () => workflowVersionColumns({ selectedId, onSelect: (version) => setChosenId(version.id) }),
        [selectedId],
    );

    return (
        <section aria-labelledby="workflow-versions-heading" className="flex flex-col gap-5">
            <div className="flex flex-col gap-3">
                <h3 id="workflow-versions-heading" className="text-sm font-semibold text-foreground">
                    Versi
                </h3>
                {versions.isLoading ? (
                    <TableSkeleton />
                ) : versions.isError ? (
                    <FeedError message="Versi gagal dimuat." onRetry={() => void versions.refetch()} />
                ) : total === 0 ? (
                    <FeedEmpty
                        title="Belum ada versi"
                        hint="Tambahkan versi pertama untuk workflow ini."
                        action={
                            has(PERMISSIONS.settings.manage) ? (
                                <Button asChild size="sm">
                                    <Link to="/system-settings/workflows/$key/versions/new" params={{ key: workflowKey }}>
                                        + Tambah Versi
                                    </Link>
                                </Button>
                            ) : undefined
                        }
                    />
                ) : (
                    <DataTable
                        tableId="settings-workflow-versions"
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
            </div>
            {selectedId && <StepsSection workflowKey={workflowKey} versionId={selectedId} />}
        </section>
    );
}

function StepsSection({ workflowKey, versionId }: { workflowKey: string; versionId: string }) {
    const version = useWorkflowVersionDetail(workflowKey, versionId);
    const columns = useMemo(workflowStepColumns, []);
    const steps = version.data?.steps ?? [];

    return (
        <div className="flex flex-col gap-3">
            <h3 className="text-sm font-semibold text-foreground">Langkah</h3>
            {version.isLoading ? (
                <TableSkeleton />
            ) : version.isError ? (
                <FeedError message="Langkah gagal dimuat." onRetry={() => void version.refetch()} />
            ) : steps.length === 0 ? (
                <FeedEmpty title="Belum ada langkah" />
            ) : (
                <DataTable
                    tableId="settings-workflow-steps"
                    columns={columns}
                    data={steps}
                    page={1}
                    pageSize={steps.length}
                    total={steps.length}
                    onPageChange={noop}
                    onPageSizeChange={noop}
                    showPagination={false}
                    persistState={false}
                />
            )}
        </div>
    );
}
