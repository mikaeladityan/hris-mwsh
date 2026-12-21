import { useQuery } from "@tanstack/react-query";
import { UserCheck, UserMinus, Users } from "lucide-react";
import { KpiCard } from "@/components/dashboard/kpi-card";
import { usePageTitle } from "@/components/providers/page-title";
import { userQueries } from "@/features/user/user.queries";
import { usePermissions } from "@/features/auth/use.permissions";
import { PERMISSIONS } from "@/shared/permissions";
import { formatNumber } from "@/lib/utils";
import { brand } from "@/lib/brand";

export function DashboardPage() {
    usePageTitle("Dashboard");
    const today = new Date().toLocaleDateString("id-ID", {
        day: "numeric",
        month: "long",
        year: "numeric",
    });

    // Dashboard itself has no permission gate — any authenticated user lands here —
    // but the user counts need `user:read`. Gate the queries so an account without
    // that key never issues a request that 403s.
    const { has } = usePermissions();
    const canViewUsers = has(PERMISSIONS.user.read);

    // Real counts from the user list endpoint (only `total` is used).
    const all = useQuery({ ...userQueries.list({ take: 1 }), enabled: canViewUsers });
    const active = useQuery({ ...userQueries.list({ take: 1, status: "ACTIVE" }), enabled: canViewUsers });
    const suspended = useQuery({ ...userQueries.list({ take: 1, status: "SUSPENDED" }), enabled: canViewUsers });

    const value = (total: number | undefined) => (canViewUsers ? formatNumber(total) : "—");
    const hint = (text: string) => (canViewUsers ? text : "Anda tidak punya akses");

    return (
        <div className="flex w-full flex-col gap-6">
            <div className="flex flex-col gap-1">
                <span className="text-[11px] font-bold uppercase tracking-[0.18em] text-primary">
                    Ringkasan
                </span>
                <h1 className="text-2xl font-bold leading-tight tracking-tight text-foreground md:text-[28px]">
                    Dashboard
                </h1>
                <p className="text-sm text-muted-foreground">
                    Selamat datang di {brand.name} &middot; per {today}.
                </p>
            </div>

            <div className="grid grid-cols-1 gap-4 sm:grid-cols-2 xl:grid-cols-3">
                <KpiCard
                    label="Total User"
                    value={value(all.data?.total)}
                    hint={hint("Akun terdaftar")}
                    accent="info"
                    icon={Users}
                    loading={canViewUsers && all.isLoading}
                />
                <KpiCard
                    label="User Aktif"
                    value={value(active.data?.total)}
                    hint={hint("Akun dengan status aktif")}
                    accent="success"
                    icon={UserCheck}
                    loading={canViewUsers && active.isLoading}
                />
                <KpiCard
                    label="User Ditangguhkan"
                    value={value(suspended.data?.total)}
                    hint={hint("Akun dengan status suspended")}
                    accent="warning"
                    icon={UserMinus}
                    loading={canViewUsers && suspended.isLoading}
                />
            </div>
        </div>
    );
}
