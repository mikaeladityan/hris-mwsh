import { useState } from "react";
import { AlertTriangle } from "lucide-react";
import { useAtomValue } from "jotai";
import { Can } from "@/components/auth/can";
import { usePageTitle } from "@/components/providers/page-title";
import { TableLoadError } from "@/components/table-load-error";
import { Alert, AlertDescription, AlertTitle } from "@/components/ui/alert";
import { Button } from "@/components/ui/button";
import { Card, CardContent, CardHeader, CardTitle } from "@/components/ui/card";
import { Skeleton } from "@/components/ui/skeleton";
import { StatusPill } from "@/components/ui/status-pill";
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from "@/components/ui/table";
import { DataTable } from "@/components/ui/table/data";
import { TableSkeleton } from "@/components/ui/usage/table.skeleton";
import { currentUserAtom } from "@/features/auth/auth.store";
import { EMPLOYEE_STATUS_LABELS } from "@/features/employee/employee.labels";
import { ApiClientError } from "@/lib/api-error";
import type { LeaveBucketBalanceDTO, LeaveLotDTO } from "@/lib/contract-types";
import { useReturnToLastPage } from "@/lib/list-page";
import { PERMISSIONS } from "@/shared/permissions";
import { LEAVE_ADMIN_TAKE, toLedgerQuery, type PagedSearch } from "../leave-list.search";
import { formatDays, formatHistoryDate } from "../leave.format";
import { BUCKET_LABELS } from "../leave.labels";
import { useLeaveBalanceDetail, useLeaveBalanceLedger } from "../use.leave";
import { LeaveAdjustPanel } from "./leave-adjust-panel";
import { LeaveLedgerColumns } from "./leave-ledger-columns";

const ledgerColumns = LeaveLedgerColumns();

function BalanceCard({ balance }: { balance: LeaveBucketBalanceDTO }) {
    return (
        <Card data-testid="leave-balance-card" className="gap-2 py-4">
            <CardHeader className="items-stretch px-4">
                <CardTitle className="text-sm font-semibold text-muted-foreground">{BUCKET_LABELS[balance.bucket]}</CardTitle>
            </CardHeader>
            <CardContent className="flex flex-col gap-1 px-4">
                <p className="text-2xl font-semibold tabular-nums">{formatDays(balance.available_units)} tersedia</p>
                <p className="text-sm text-muted-foreground tabular-nums">{formatDays(balance.balance_units)} saldo</p>
                <p className="text-sm text-muted-foreground tabular-nums">{formatDays(balance.held_units)} ditahan</p>
            </CardContent>
        </Card>
    );
}

const period = (lot: LeaveLotDTO): string =>
    lot.period_start && lot.period_end ? `${formatHistoryDate(lot.period_start)} – ${formatHistoryDate(lot.period_end)}` : "—";

function LotTable({ lots }: { lots: readonly LeaveLotDTO[] }) {
    return (
        <section aria-label="Rincian Saldo" className="flex flex-col gap-2">
            <h2 className="text-base font-bold text-foreground">Rincian Saldo</h2>
            <div className="overflow-auto rounded-md border border-border">
                <Table>
                    <TableHeader>
                        <TableRow>
                            <TableHead>Jenis Saldo</TableHead>
                            <TableHead>Periode</TableHead>
                            <TableHead>Sisa</TableHead>
                            <TableHead>Hangus Pada</TableHead>
                        </TableRow>
                    </TableHeader>
                    <TableBody>
                        {lots.length === 0 ? (
                            <TableRow>
                                <TableCell colSpan={4} className="text-center text-muted-foreground">
                                    Tidak ada saldo yang terbuka
                                </TableCell>
                            </TableRow>
                        ) : (
                            lots.map((lot) => (
                                <TableRow key={lot.id}>
                                    <TableCell>{BUCKET_LABELS[lot.bucket]}</TableCell>
                                    <TableCell className="tabular-nums">{period(lot)}</TableCell>
                                    <TableCell className="tabular-nums">{formatDays(lot.units_left)}</TableCell>
                                    <TableCell className="tabular-nums">{formatHistoryDate(lot.expires_on)}</TableCell>
                                </TableRow>
                            ))
                        )}
                    </TableBody>
                </Table>
            </div>
        </section>
    );
}

interface Props {
    employeeId: string;
    search: PagedSearch;
    onSearch: (next: PagedSearch) => void;
}

/**
 * `/cuti/saldo/$employeeId`: object page, display (leave ui.md → Balance detail; DS-F03). Header with the primary action
 * `Sesuaikan Saldo`, two balance cards, `Rincian Saldo`, and the ledger `Riwayat` (paged, take 25). The button is hidden for
 * the own balance; the API still answers 403 (BR15, AC19).
 */
export function LeaveBalanceDetail({ employeeId, search, onSearch }: Props) {
    const [adjustOpen, setAdjustOpen] = useState(false);
    const user = useAtomValue(currentUserAtom);
    const detail = useLeaveBalanceDetail(employeeId);
    const ledger = useLeaveBalanceLedger(employeeId, toLedgerQuery(search));
    usePageTitle(detail.data ? `Saldo ${detail.data.employee_name}` : "Saldo Cuti");
    // A ledger page behind the last page keeps its pager and moves to the last page (DS-G06).
    useReturnToLastPage({
        page: search.page,
        total: ledger.data?.total,
        take: LEAVE_ADMIN_TAKE,
        settled: !ledger.isFetching,
        onPage: (page) => onSearch({ ...search, page }),
    });

    if (detail.isLoading) {
        return (
            <div data-testid="leave-detail-skeleton" className="flex flex-col gap-3">
                <Skeleton className="h-10 w-64" />
                <Skeleton className="h-24 w-full" />
                <Skeleton className="h-24 w-full" />
            </div>
        );
    }

    if (detail.error instanceof ApiClientError && detail.error.status === 404) {
        return (
            <Alert variant="destructive">
                <AlertTriangle aria-hidden="true" />
                <AlertTitle>Karyawan tidak ditemukan</AlertTitle>
            </Alert>
        );
    }

    if (detail.isError || !detail.data) {
        return (
            <Alert variant="destructive">
                <AlertTriangle aria-hidden="true" />
                <AlertTitle>Saldo cuti gagal dimuat.</AlertTitle>
                <AlertDescription>
                    <Button variant="outline" size="sm" onClick={() => void detail.refetch()}>
                        Coba Lagi
                    </Button>
                </AlertDescription>
            </Alert>
        );
    }

    const data = detail.data;
    const entries = ledger.data?.items ?? [];
    const isOwnBalance = user?.employee_id === employeeId;

    return (
        <div className="flex w-full flex-col gap-6">
            <div className="flex flex-col gap-2 sm:flex-row sm:items-center sm:justify-between">
                <div className="flex flex-col gap-1">
                    <h1 className="text-2xl font-bold tracking-tight md:text-[28px]">
                        {data.employee_name} <span className="text-muted-foreground">({data.employee_number})</span>
                    </h1>
                    <div>
                        <StatusPill className="border-border bg-muted text-muted-foreground">{EMPLOYEE_STATUS_LABELS[data.status]}</StatusPill>
                    </div>
                </div>
                {!isOwnBalance && (
                    <Can perm={PERMISSIONS.leave.balanceAdjust}>
                        <Button type="button" onClick={() => setAdjustOpen(true)}>
                            Sesuaikan Saldo
                        </Button>
                    </Can>
                )}
            </div>
            <section aria-label="Saldo" className="grid gap-3 sm:grid-cols-2">
                {data.balances.map((balance) => (
                    <BalanceCard key={balance.bucket} balance={balance} />
                ))}
            </section>
            <LotTable lots={data.lots} />
            <section aria-label="Riwayat" className="flex flex-col gap-2">
                <h2 className="text-base font-bold text-foreground">Riwayat</h2>
                {ledger.isError ? (
                    <TableLoadError object="riwayat saldo" onRetry={() => void ledger.refetch()} />
                ) : ledger.isLoading ? (
                    <TableSkeleton />
                ) : !ledger.isFetching && ledger.data?.total === 0 ? (
                    <p className="py-6 text-center text-sm text-muted-foreground">Belum ada riwayat saldo</p>
                ) : (
                    <DataTable
                        tableId="leave-balance-ledger"
                        columns={ledgerColumns}
                        data={entries}
                        getRowId={(row) => row.id}
                        page={search.page}
                        pageSize={LEAVE_ADMIN_TAKE}
                        total={ledger.data?.total ?? 0}
                        pageLength={[LEAVE_ADMIN_TAKE]}
                        onPageChange={(page) => onSearch({ ...search, page })}
                        onPageSizeChange={() => undefined}
                    />
                )}
            </section>
            <LeaveAdjustPanel open={adjustOpen} employeeId={employeeId} onClose={() => setAdjustOpen(false)} />
        </div>
    );
}
