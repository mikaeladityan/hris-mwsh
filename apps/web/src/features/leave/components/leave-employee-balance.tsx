import { AlertTriangle } from "lucide-react";
import { Alert, AlertDescription, AlertTitle } from "@/components/ui/alert";
import { Button } from "@/components/ui/button";
import { Card, CardContent, CardHeader, CardTitle } from "@/components/ui/card";
import { Skeleton } from "@/components/ui/skeleton";
import type { LeaveBucketBalanceDTO, LeaveNextExpiryDTO } from "@/lib/contract-types";
import { expiryLine, formatDays } from "../leave.format";
import { BUCKET_LABELS } from "../leave.labels";
import { useMyLeaveBalances } from "../use.leave";

function BalanceCard({ balance, nextExpiry }: { balance: LeaveBucketBalanceDTO; nextExpiry: LeaveNextExpiryDTO | null }) {
    // The lapse line belongs to the bucket of its lot (BR4).
    const lapse = nextExpiry?.bucket === balance.bucket ? expiryLine(nextExpiry) : null;
    return (
        <Card data-testid="leave-balance-card" className="gap-2 py-4">
            <CardHeader className="items-stretch px-4">
                <CardTitle className="text-sm font-semibold text-muted-foreground">{BUCKET_LABELS[balance.bucket]}</CardTitle>
            </CardHeader>
            <CardContent className="flex flex-col gap-1 px-4">
                <p className="text-2xl font-semibold tabular-nums">{formatDays(balance.available_units)} tersedia</p>
                <p className="text-sm text-muted-foreground tabular-nums">{formatDays(balance.balance_units)} saldo</p>
                {balance.held_units > 0 && (
                    <p className="text-sm text-muted-foreground tabular-nums">{formatDays(balance.held_units)} ditahan</p>
                )}
                {lapse && <p className="text-sm text-warning">{lapse}</p>}
            </CardContent>
        </Card>
    );
}

/** The two balance cards and the lapse line of `/me/permohonan/saldo` (leave ui.md → Own balance tab, AC4, AC7, AC24). */
export function LeaveEmployeeBalance() {
    const { data, isLoading, isError, refetch } = useMyLeaveBalances();

    if (isLoading) {
        return (
            <div data-testid="leave-balance-skeleton" className="flex flex-col gap-3">
                <Skeleton className="h-24 w-full" />
                <Skeleton className="h-24 w-full" />
            </div>
        );
    }

    if (isError || !data) {
        return (
            <Alert variant="destructive">
                <AlertTriangle aria-hidden="true" />
                <AlertTitle>Saldo cuti gagal dimuat.</AlertTitle>
                <AlertDescription>
                    <Button variant="outline" size="sm" onClick={() => void refetch()}>
                        Coba Lagi
                    </Button>
                </AlertDescription>
            </Alert>
        );
    }

    return (
        <section aria-label="Saldo Cuti" className="flex flex-col gap-3">
            {data.balances.map((balance) => (
                <BalanceCard key={balance.bucket} balance={balance} nextExpiry={data.next_expiry} />
            ))}
        </section>
    );
}
