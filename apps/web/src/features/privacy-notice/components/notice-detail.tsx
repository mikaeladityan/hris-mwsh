import { useState, type ReactNode } from "react";
import { Link, notFound, useNavigate } from "@tanstack/react-router";
import type { ColumnDef } from "@tanstack/react-table";
import { useAtomValue } from "jotai";
import { ChevronLeft, MoreHorizontal } from "lucide-react";
import { Can } from "@/components/auth/can";
import { usePageTitle } from "@/components/providers/page-title";
import { TableLoadError } from "@/components/table-load-error";
import { Alert, AlertDescription } from "@/components/ui/alert";
import { Button } from "@/components/ui/button";
import { Card, CardContent } from "@/components/ui/card";
import { DropdownMenu, DropdownMenuContent, DropdownMenuItem, DropdownMenuTrigger } from "@/components/ui/dropdown-menu";
import { Skeleton } from "@/components/ui/skeleton";
import { StatusPill } from "@/components/ui/status-pill";
import { DataTable } from "@/components/ui/table/data";
import { currentUserAtom } from "@/features/auth/auth.store";
import { usePermissions } from "@/features/auth/use.permissions";
import { ApiClientError } from "@/lib/api-error";
import type { ResponsePrivacyNoticeHistoryDTO, ResponsePrivacyNoticeStepDTO, ResponsePrivacyNoticeVersionDTO } from "@/lib/contract-types";
import { formatWib } from "@/lib/utils";
import { PERMISSIONS } from "@/shared/permissions";
import {
    DRAFT_NUMBER_LABEL,
    MATERIAL_LABELS,
    NOTICE_DECISION_LABELS,
    NOTICE_STATUS_LABELS,
    NOTICE_STATUS_STYLES,
    NOTICE_STEP_STATUS_LABELS,
    REVIEW_KEYS,
    permissionLabel,
} from "../privacy-notice.labels";
import { usePrivacyNoticeVersion } from "../use.privacy-notice";
import { NoticeDecisionDialogs, currentStepOf, type NoticeDialogKind } from "./notice-dialogs";
import { NoticeForm } from "./notice-form";

const EMPTY = "—";
const plainHeader = (label: string) => <span className="text-[9px] font-black uppercase">{label}</span>;

const Fact = ({ label, children }: { label: string; children: ReactNode }) => (
    <div className="flex flex-col gap-0.5">
        <dt className="text-[10px] font-extrabold uppercase text-muted-foreground">{label}</dt>
        <dd className="text-sm text-foreground">{children}</dd>
    </div>
);

const Section = ({ title, children }: { title: string; children: ReactNode }) => (
    <section aria-label={title} className="space-y-3">
        <h2 className="text-sm font-bold text-foreground">{title}</h2>
        {children}
    </section>
);

/** Read-only table of one record list: full, no paging, no saved column state. */
function FullTable<TData>({ tableId, columns, data, getRowId }: { tableId: string; columns: ColumnDef<TData>[]; data: TData[]; getRowId: (row: TData) => string }) {
    return (
        <DataTable
            tableId={tableId}
            columns={columns}
            data={data}
            getRowId={getRowId}
            page={1}
            pageSize={Math.max(data.length, 1)}
            total={data.length}
            onPageChange={() => undefined}
            onPageSizeChange={() => undefined}
            showPagination={false}
            persistState={false}
            virtualize={false}
        />
    );
}

const text = (value: string) => <span className="text-sm text-foreground">{value}</span>;

const STEP_COLUMNS: ColumnDef<ResponsePrivacyNoticeStepDTO>[] = [
    { id: "step_order", meta: { label: "#" }, header: () => plainHeader("#"), cell: ({ row }) => <span className="text-sm font-bold tabular-nums">{row.original.step_order}</span> },
    { id: "reviewer", meta: { label: "Peninjau" }, header: () => plainHeader("Peninjau"), cell: ({ row }) => text(permissionLabel(row.original.approver_permission)) },
    { id: "status", meta: { label: "Status" }, header: () => plainHeader("Status"), cell: ({ row }) => text(NOTICE_STEP_STATUS_LABELS[row.original.status]) },
    { id: "due_at", meta: { label: "Batas Waktu" }, header: () => plainHeader("Batas Waktu"), cell: ({ row }) => text(row.original.due_at ? formatWib(row.original.due_at) : EMPTY) },
    {
        id: "decision",
        meta: { label: "Keputusan" },
        header: () => plainHeader("Keputusan"),
        cell: ({ row }) => text(row.original.decided_at ? `${row.original.decided_by?.name ?? EMPTY} · ${formatWib(row.original.decided_at)}` : EMPTY),
    },
];

const HISTORY_COLUMNS: ColumnDef<ResponsePrivacyNoticeHistoryDTO>[] = [
    { id: "decided_at", meta: { label: "Waktu" }, header: () => plainHeader("Waktu"), cell: ({ row }) => text(formatWib(row.original.decided_at)) },
    { id: "step_order", meta: { label: "Langkah" }, header: () => plainHeader("Langkah"), cell: ({ row }) => text(`${row.original.step_order} (putaran ${row.original.round})`) },
    { id: "actor", meta: { label: "Pelaku" }, header: () => plainHeader("Pelaku"), cell: ({ row }) => text(row.original.actor?.name ?? EMPTY) },
    { id: "decision", meta: { label: "Keputusan" }, header: () => plainHeader("Keputusan"), cell: ({ row }) => text(NOTICE_DECISION_LABELS[row.original.decision]) },
    { id: "reason", meta: { label: "Alasan" }, header: () => plainHeader("Alasan"), cell: ({ row }) => text(row.original.reason ?? EMPTY) },
];

/** A draft can be deleted only while it was never submitted (BR1, P-AC1). */
const neverSubmitted = (version: ResponsePrivacyNoticeVersionDTO): boolean =>
    version.status === "DRAFT" && version.version_no === null && version.history.length === 0;

/**
 * `/privacy-notice/$id` (privacy-notice/ui.md; DS-F03, DS-B03). A draft opens in edit mode for a holder of
 * `privacy-notice:manage` (the form, with "Hapus Draf" in the header menu while it was never submitted). Any other
 * status, or a reader without the key, sees the display page with the decision footer. The API says who may decide
 * (`can_decide`); this page adds the permission key and hides the pair from the author (FS01, P-AC4).
 */
export function NoticeDetail({ id }: { id: string }) {
    const detail = usePrivacyNoticeVersion(id);
    const { has, hasAny } = usePermissions();
    const me = useAtomValue(currentUserAtom);
    const navigate = useNavigate();
    const [dialog, setDialog] = useState<NoticeDialogKind | null>(null);
    const version = detail.data;
    usePageTitle(version ? `Versi ${version.version_no ?? DRAFT_NUMBER_LABEL} — ${version.title}` : "Detail Pemberitahuan Privasi");

    if (detail.isError) {
        // A missing or out-of-scope version is the standard not-found page (ADR 0035).
        if (detail.error instanceof ApiClientError && detail.error.status === 404) throw notFound();
        return <TableLoadError object="pemberitahuan privasi" onRetry={() => void detail.refetch()} />;
    }
    if (!version) {
        return (
            <div className="flex flex-col gap-4" aria-busy="true">
                <Skeleton className="h-8 w-72" />
                <Skeleton className="h-40 w-full" />
            </div>
        );
    }

    const canManage = has(PERMISSIONS.privacyNotice.manage);
    const isAuthor = version.author !== null && version.author.id === me?.id;
    const canDecide = version.status === "IN_REVIEW" && version.can_decide && hasAny(REVIEW_KEYS) && !isAuthor;
    const { step } = currentStepOf(version);
    const deleteMenu = canManage && neverSubmitted(version) && (
        <DropdownMenu>
            <DropdownMenuTrigger asChild>
                <Button type="button" variant="outline" size="sm" aria-label="Lainnya">
                    Lainnya <MoreHorizontal aria-hidden className="ml-1 size-4" />
                </Button>
            </DropdownMenuTrigger>
            <DropdownMenuContent align="end" className="w-48">
                <DropdownMenuItem onSelect={() => setDialog("delete")}>Hapus Draf</DropdownMenuItem>
            </DropdownMenuContent>
        </DropdownMenu>
    );
    const dialogs = (
        <NoticeDecisionDialogs version={version} open={dialog} onClose={() => setDialog(null)} onDeleted={() => void navigate({ to: "/privacy-notice" })} />
    );

    if (version.status === "DRAFT" && canManage) {
        return (
            <>
                <NoticeForm version={version} headerExtra={deleteMenu || undefined} />
                {dialogs}
            </>
        );
    }

    return (
        <div className="flex w-full flex-col gap-6">
            <div className="flex flex-col gap-2">
                <Link to="/privacy-notice" className="inline-flex w-fit items-center gap-1 text-xs font-medium text-muted-foreground hover:text-foreground">
                    <ChevronLeft aria-hidden className="size-4" /> Daftar Pemberitahuan
                </Link>
                <div className="flex flex-wrap items-center gap-3">
                    <h1 className="text-2xl font-bold tracking-tight md:text-[28px]">
                        Versi {version.version_no ?? DRAFT_NUMBER_LABEL} — {version.title}
                    </h1>
                    <StatusPill className={NOTICE_STATUS_STYLES[version.status]}>{NOTICE_STATUS_LABELS[version.status]}</StatusPill>
                </div>
                <section aria-label="Ringkasan Versi">
                    <dl className="grid gap-4 sm:grid-cols-2 lg:grid-cols-5">
                        <Fact label="Perusahaan">{version.companies.map((company) => company.name).join(", ") || EMPTY}</Fact>
                        <Fact label="Material">{version.material === null ? EMPTY : MATERIAL_LABELS[String(version.material) as "true" | "false"]}</Fact>
                        <Fact label="Penulis">{version.author?.name ?? EMPTY}</Fact>
                        <Fact label="Diajukan">{version.submitted_at ? formatWib(version.submitted_at) : EMPTY}</Fact>
                        <Fact label="Dipublikasikan">{version.published_at ? formatWib(version.published_at) : EMPTY}</Fact>
                    </dl>
                </section>
            </div>

            {version.status === "IN_REVIEW" && step && (
                <Alert>
                    <AlertDescription>{`Menunggu keputusan langkah ${step.step_order}: ${permissionLabel(step.approver_permission)}`}</AlertDescription>
                </Alert>
            )}

            <Card className="rounded-md border-border shadow-none">
                <CardContent className="space-y-8 p-4 md:p-6">
                    <Section title="Isi">
                        {/* The body is plain text: React escapes it, and `whitespace-pre-wrap` keeps the line breaks (P-AC31). */}
                        <p className="whitespace-pre-wrap break-words text-sm text-foreground">{version.body}</p>
                    </Section>
                    <Section title="Alur Peninjauan">
                        {version.steps.length === 0 ? (
                            <p className="text-sm text-muted-foreground">Belum diajukan.</p>
                        ) : (
                            <FullTable tableId="privacy-notice-steps" columns={STEP_COLUMNS} data={version.steps} getRowId={(row) => `${row.round}-${row.step_order}`} />
                        )}
                    </Section>
                    <Section title="Riwayat">
                        {version.history.length === 0 ? (
                            <p className="text-sm text-muted-foreground">Belum ada keputusan.</p>
                        ) : (
                            <FullTable
                                tableId="privacy-notice-history"
                                columns={HISTORY_COLUMNS}
                                data={version.history}
                                getRowId={(row) => `${row.round}-${row.step_order}-${row.decided_at}`}
                            />
                        )}
                    </Section>
                    {version.status === "PUBLISHED" && version.ack && (
                        <Section title="Pengakuan">
                            <dl className="grid gap-4 sm:grid-cols-3">
                                <Fact label="Sudah Mengakui">{version.ack.ack_count}</Fact>
                                <Fact label="Target">{version.ack.audience_count}</Fact>
                                <Fact label="Belum Mengakui">{version.ack.not_acknowledged_count}</Fact>
                            </dl>
                        </Section>
                    )}
                </CardContent>
            </Card>

            {canDecide && (
                // The catalog has no single decide key: the step key is one of the three review keys (FS01, UX only).
                <Can anyOf={REVIEW_KEYS}>
                    {/* Decision pair (DS-B03): Setujui carries the success meaning; Tolak is the plain secondary. */}
                    <div className="flex justify-end gap-2 border-t border-border pt-4">
                        <Button type="button" variant="outline" onClick={() => setDialog("reject")}>
                            Tolak
                        </Button>
                        <Button type="button" variant="success" className="font-bold" onClick={() => setDialog("approve")}>
                            Setujui
                        </Button>
                    </div>
                </Can>
            )}
            {dialogs}
        </div>
    );
}
