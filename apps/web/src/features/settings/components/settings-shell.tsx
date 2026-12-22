import { Link, Outlet, useLocation } from "@tanstack/react-router";
import { Badge } from "@/components/ui/badge";
import { Tabs, TabsList, TabsTrigger } from "@/components/ui/tabs";
import { usePermissions } from "@/features/auth/use.permissions";
import { usePageTitle } from "@/components/providers/page-title";
import { useApprovalCount } from "../approval/use.approval";
import { PERMISSIONS } from "@/shared/permissions";
import { SETTINGS_TABS } from "../settings-access";

/** Title "Pengaturan" and one tab per area; each tab is a child route (`ui.md` → Shell). */
export function SettingsShell() {
    usePageTitle("Pengaturan");
    const { has } = usePermissions();
    const { pathname } = useLocation();
    const tabs = SETTINGS_TABS.filter((tab) => has(tab.perm));
    const active = tabs.find((tab) => pathname.startsWith(`/system-settings/${tab.key}`));
    const approvalCount = useApprovalCount({ status: "pending", assigned_to_me: true }, has(PERMISSIONS.settings.read));

    return (
        <div className="flex flex-col gap-4">
            <h1 className="text-2xl font-bold tracking-tight text-foreground">Pengaturan</h1>
            <Tabs value={active?.key ?? ""}>
                <TabsList>
                    {tabs.map((tab) => (
                        <TabsTrigger key={tab.key} value={tab.key} asChild>
                            <Link to={tab.to}>
                                {tab.title}
                                {tab.key === "approvals" && approvalCount.data ? (
                                    <Badge variant="secondary">{approvalCount.data}</Badge>
                                ) : null}
                            </Link>
                        </TabsTrigger>
                    ))}
                </TabsList>
            </Tabs>
            <Outlet />
        </div>
    );
}
