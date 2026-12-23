import { useState, type ReactNode } from "react";
import { Link, notFound } from "@tanstack/react-router";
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
import { useLookupReferenceItems } from "@/features/settings/lookup/use.lookup";
import { ApiClientError } from "@/lib/api-error";
import type { ResponseCalendarChangeDTO, ResponseCalendarChangeItemDTO, ResponseCalendarChangeStepDTO } from "@/lib/contract-types";
import { formatCalendarDate, formatWib } from "@/lib/utils";
import { PERMISSIONS } from "@/shared/permissions";
import {
    CALENDAR_EFFECT_LABELS,
    CALENDAR_ORIGIN_LABELS,
    CALENDAR_SOURCE_DAY_KIND_LABELS,
    CHANGE_ACTION_LABELS,
    CHANGE_ENDED_ALERTS,
    CHANGE_STATUS_LABELS,
    CHANGE_STATUS_STYLES,
    CHANGE_STEP_STATUS_LABELS,
    SYSTEM_MAKER_LABEL,
} from "../calendar.labels";
import { useCalendarChange } from "../use.calendar";
import { permissionLabel } from "./approval-flow";
import { DecisionDialogs, type DecisionKind } from "./decision-dialogs";

const EMPTY = "—";
const plainHeader = (label: string) => <span className="text-[9px] font-black uppercase">{label}</span>;
const date = (value: string | null | undefined) => (value ? formatCalendarDate(new Date(value)) : EMPTY);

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

/** An item carries only the fields of its action; the rest comes from the entry it touches (api.md endpoint 10). */
function itemValues(item: ResponseCalendarChangeItemDTO) {
    return {
        entryDate: item.entry_date ?? item.entry?.entry_date ?? null,
        effect: item.effect ?? item.entry?.effect ?? null,
        dayType: item.day_type ?? item.entry?.day_type ?? null,
        name: item.name ?? item.entry?.name ?? null,
    };
}

function itemColumns(employeeTypeName: (id: string) => string): ColumnDef<ResponseCalendarChangeItemDTO>[] {
    return [
        {
            id: "action",
            meta: { label: "Aksi" },
            header: () => plainHeader("Aksi"),
            cell: ({ row }) => <span className="text-sm font-bold text-foreground">{CHANGE_ACTION_LABELS[row.original.action]}</span>,
        },
        {
            id: "entry_date",
            meta: { label: "Tanggal" },
            header: () => plainHeader("Tanggal"),
            cell: ({ row }) => <span className="text-sm tabular-nums text-foreground">{date(itemValues(row.original).entryDate)}</span>,
        },
        {
            id: "effect",
            meta: { label: "Efek" },
            header: () => plainHeader("Efek"),
            cell: ({ row }) => {
                const { effect } = itemValues(row.original);
                return <span className="text-sm text-foreground">{effect ? CALENDAR_EFFECT_LABELS[effect] : EMPTY}</span>;
            },
        },
        {
            id: "day_type",
            meta: { label: "Jenis" },
            header: () => plainHeader("Jenis"),
            cell: ({ row }) => <span className="text-sm text-foreground">{itemValues(row.original).dayType?.name ?? EMPTY}</span>,
        },
        {
            id: "name",
            meta: { label: "Nama" },
            header: () => plainHeader("Nama"),
            cell: ({ row }) => <span className="text-sm text-foreground">{itemValues(row.original).name ?? EMPTY}</span>,
        },
        {
            id: "employee_types",
            meta: { label: "Berlaku Untuk" },
            header: () => plainHeader("Berlaku Untuk"),
            cell: ({ row }) => {
                const ids = row.original.employee_type_ids;
                // An empty list on an ADD means all employee types; on another action it means no change.
                const text = ids.length > 0 ? ids.map(employeeTypeName).join(", ") : row.original.action === "ADD" ? "Semua" : EMPTY;
                return <span className="text-sm text-foreground">{text}</span>;
            },
        },
        {
            id: "result",
            meta: { label: "Hasil" },
            header: () => plainHeader("Hasil"),
            cell: ({ row }) => <span className="text-sm text-foreground">{row.original.result ?? EMPTY}</span>,
        },
    ];
}

const STEP_COLUMNS: ColumnDef<ResponseCalendarChangeStepDTO>[] = [
    {
        id: "step_order",
        meta: { label: "Langkah" },
        header: () => plainHeader("#"),
        cell: ({ row }) => <span className="text-sm font-bold tabular-nums text-foreground">{row.original.step_order}</span>,
    },
    {
        id: "approver",
        meta: { label: "Penyetuju" },
        header: () => plainHeader("Penyetuju"),
        cell: ({ row }) => <span className="text-sm text-foreground">{permissionLabel(row.original.approver_permission)}</span>,
    },
    {
        id: "status",
        meta: { label: "Status" },
        header: () => plainHeader("Status"),
        cell: ({ row }) => <span className="text-sm text-foreground">{CHANGE_STEP_STATUS_LABELS[row.original.status]}</span>,
    },
    {
        id: "due_at",
        meta: { label: "Batas Waktu" },
        header: () => plainHeader("Batas Waktu"),
        cell: ({ row }) => <span className="text-sm tabular-nums text-foreground">{row.original.due_at ? formatWib(row.original.due_at) : EMPTY}</span>,
    },
    {
        id: "decision",
        meta: { label: "Keputusan" },
        header: () => plainHeader("Keputusan"),
        cell: ({ row }) => {
            const step = row.original;
            if (!step.decided_by) return <span className="text-sm text-muted-foreground">{EMPTY}</span>;
            return (
                <div className="flex flex-col text-sm text-foreground">
                    <span>
                        {step.decided_by.name}
                        {step.decided_at ? ` · ${formatWib(step.decided_at)}` : ""}
                    </span>
                    {step.reason && <span className="text-xs text-muted-foreground">{step.reason}</span>}
                </div>
            );
        },
    },
];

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

/** Per item on an entry: the value the holiday source gave beside the value the request proposes (BR26, C-AC41). */
function SourceHistory({ change, proposer }: { change: ResponseCalendarChangeDTO; proposer: string }) {
    const touched = change.items.filter((item) => item.entry !== null);
    return (
        <Section title="Nilai Sumber dan Riwayat">
            <dl className="grid gap-4 sm:grid-cols-3">
                <Fact label="Pengusul">{proposer}</Fact>
                <Fact label="Pemutus">{change.decider?.name ?? EMPTY}</Fact>
                <Fact label="Waktu Keputusan">{change.decided_at ? formatWib(change.decided_at) : EMPTY}</Fact>
            </dl>
            <ul className="space-y-2">
                {touched.map((item) => {
                    const entry = item.entry;
                    if (!entry) return null;
                    const proposed = [
                        item.effect ? `Efek ${CALENDAR_EFFECT_LABELS[item.effect]}` : null,
                        item.day_type ? `Jenis ${item.day_type.name}` : null,
                        item.name ? `Nama ${item.name}` : null,
                        item.action === "MOVE" && item.entry_date ? `Tanggal ${date(item.entry_date)}` : null,
                        item.action === "REMOVE" ? "Dihapus" : null,
                    ].filter((part): part is string => part !== null);
                    return (
                        <li key={item.seq} className="grid gap-2 rounded-md border border-border p-3 text-sm sm:grid-cols-3">
                            <div>
                                <div className="text-[10px] font-extrabold uppercase text-muted-foreground">Item {item.seq} · {CHANGE_ACTION_LABELS[item.action]}</div>
                                <div className="text-foreground">{CALENDAR_ORIGIN_LABELS[entry.origin]}</div>
                            </div>
                            <div>
                                <div className="text-[10px] font-extrabold uppercase text-muted-foreground">Nilai Sumber</div>
                                <div className="text-foreground">
                                    {entry.source
                                        ? `${date(entry.source.date)} · ${entry.source.name} · ${CALENDAR_SOURCE_DAY_KIND_LABELS[entry.source.day_kind]}`
                                        : "Tidak ada nilai sumber"}
                                </div>
                            </div>
                            <div>
                                <div className="text-[10px] font-extrabold uppercase text-muted-foreground">Nilai Usulan</div>
                                <div className="text-foreground">{proposed.length > 0 ? proposed.join(" · ") : EMPTY}</div>
                            </div>
                        </li>
                    );
                })}
            </ul>
        </Section>
    );
}

/**
 * `/calendar/changes/$id`: object page, display, with a decision footer (calendar/ui.md; DS-F03, DS-B03). The API says who
 * may decide (`can_decide`); this page only adds the permission key (FS01). "Batalkan Permintaan" is for the maker of a
 * pending request and never for SYNC.
 */
export function ChangeDetail({ id }: { id: string }) {
    const detail = useCalendarChange(id);
    const { has } = usePermissions();
    const me = useAtomValue(currentUserAtom);
    const employeeTypes = useLookupReferenceItems("employee_type", {});
    const [dialog, setDialog] = useState<DecisionKind | null>(null);
    const change = detail.data;
    usePageTitle(change ? `Perubahan Kalender — ${change.calendar.name}` : "Detail Perubahan Kalender");

    if (detail.isError) {
        // A missing or out-of-scope request is the standard not-found page (ADR 0035).
        if (detail.error instanceof ApiClientError && detail.error.status === 404) throw notFound();
        return <TableLoadError object="perubahan kalender" onRetry={() => void detail.refetch()} />;
    }
    if (!change) {
        return (
            <div className="flex flex-col gap-4" aria-busy="true">
                <Skeleton className="h-8 w-72" />
                <Skeleton className="h-40 w-full" />
            </div>
        );
    }

    const typeNames = new Map((employeeTypes.data?.pages.flatMap((page) => page.items) ?? []).map((item) => [item.id, item.name]));
    const maker = change.origin === "SYNC" || !change.maker ? SYSTEM_MAKER_LABEL : change.maker.name;
    const proposer = change.origin === "SYNC" || !change.proposer ? SYSTEM_MAKER_LABEL : change.proposer.name;
    const endedAlert = CHANGE_ENDED_ALERTS[change.status];
    const canCancel = has(PERMISSIONS.calendar.manage) && change.status === "PENDING" && change.origin === "MANUAL" && change.maker?.id === me?.id;
    const canDecide = change.status === "PENDING" && change.can_decide;

    return (
        <div className="flex w-full flex-col gap-6">
            <div className="flex flex-col gap-2">
                <Link to="/calendar/changes" className="inline-flex w-fit items-center gap-1 text-xs font-medium text-muted-foreground hover:text-foreground">
                    <ChevronLeft aria-hidden className="size-4" /> Daftar Perubahan
                </Link>
                <div className="flex flex-wrap items-center justify-between gap-2">
                    <div className="flex flex-wrap items-center gap-3">
                        <h1 className="text-2xl font-bold tracking-tight md:text-[28px]">Perubahan Kalender — {change.calendar.name}</h1>
                        <StatusPill className={CHANGE_STATUS_STYLES[change.status]}>{CHANGE_STATUS_LABELS[change.status]}</StatusPill>
                    </div>
                    {canCancel && (
                        <DropdownMenu>
                            <DropdownMenuTrigger asChild>
                                <Button type="button" variant="outline" size="sm" aria-label="Lainnya">
                                    Lainnya <MoreHorizontal aria-hidden className="ml-1 size-4" />
                                </Button>
                            </DropdownMenuTrigger>
                            <DropdownMenuContent align="end" className="w-52">
                                <DropdownMenuItem onSelect={() => setDialog("cancel")}>Batalkan Permintaan</DropdownMenuItem>
                            </DropdownMenuContent>
                        </DropdownMenu>
                    )}
                </div>
                <section aria-label="Ringkasan Permintaan">
                    <dl className="grid gap-4 sm:grid-cols-2 lg:grid-cols-5">
                        <Fact label="Kalender">
                            <Link to="/calendar/$id" params={{ id: change.calendar.id }} className="font-bold hover:underline">
                                {change.calendar.name}
                            </Link>
                        </Fact>
                        <Fact label="Pengaju">{maker}</Fact>
                        <Fact label="Diajukan">{formatWib(change.submitted_at)}</Fact>
                        <Fact label="Status">{CHANGE_STATUS_LABELS[change.status]}</Fact>
                        <Fact label="Alasan">{change.reason || EMPTY}</Fact>
                    </dl>
                </section>
                {change.source_run?.finished_at && (
                    <p className="text-xs text-muted-foreground">Dari sinkronisasi selesai {formatWib(change.source_run.finished_at)}</p>
                )}
            </div>

            {endedAlert && (
                <Alert variant="warning">
                    <AlertDescription>{endedAlert}</AlertDescription>
                </Alert>
            )}
            {change.status === "PENDING" && change.current_step !== null && (
                <Alert>
                    <AlertDescription>{`Menunggu keputusan langkah ${change.current_step}`}</AlertDescription>
                </Alert>
            )}

            <Card className="rounded-md border-border shadow-none">
                <CardContent className="space-y-8 p-4 md:p-6">
                    <Section title="Item Perubahan">
                        <FullTable
                            tableId="calendar-change-items"
                            columns={itemColumns((typeId) => typeNames.get(typeId) ?? typeId)}
                            data={change.items}
                            getRowId={(row) => String(row.seq)}
                        />
                    </Section>
                    <SourceHistory change={change} proposer={proposer} />
                    <Section title="Langkah Persetujuan">
                        <FullTable tableId="calendar-change-steps" columns={STEP_COLUMNS} data={change.steps} getRowId={(row) => String(row.step_order)} />
                    </Section>
                </CardContent>
            </Card>

            {canDecide && (
                <Can perm={PERMISSIONS.calendar.approve}>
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

            <DecisionDialogs change={change} open={dialog} onClose={() => setDialog(null)} />
        </div>
    );
}
