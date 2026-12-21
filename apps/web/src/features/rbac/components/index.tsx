import { useMemo } from "react";
import { ListOrdered, Network } from "lucide-react";
import { usePageTitle } from "@/components/providers/page-title";
import { Card, CardContent } from "@/components/ui/card";
import { Tabs, TabsContent, TabsList, TabsTrigger } from "@/components/ui/tabs";
import { usePermissions } from "@/features/auth/use.permissions";
import { OrgChartPanel } from "@/features/rbac/division/components/org-chart-panel";
import { RankPanel } from "@/features/rbac/position/components/rank-panel";
import { rbacAccess } from "@/features/rbac/rbac-access";

export function RbacSettingsPage() {
    usePageTitle("Struktur Organisasi");
    const { perms, isSuperAdmin } = usePermissions();
    const access = useMemo(() => rbacAccess(perms, isSuperAdmin), [perms, isSuperAdmin]);

    return (
        <div className="flex w-full flex-col gap-5">
            <div>
                <h1 className="text-2xl font-bold tracking-tight bg-linear-to-r from-primary to-primary/60 bg-clip-text text-transparent uppercase">
                    Struktur Organisasi
                </h1>
                <p className="text-sm text-muted-foreground font-medium">
                    Atur divisi, posisi, jabatan, dan hak akses. Klik kotak divisi atau jabatan untuk membuka detailnya.
                </p>
            </div>

            {!access.canView ? (
                <Card className="rounded-md border-border shadow-none">
                    <CardContent className="p-10 text-center text-sm text-muted-foreground">
                        Anda tidak memiliki akses ke struktur organisasi.
                    </CardContent>
                </Card>
            ) : (
                <Tabs defaultValue="chart">
                    <TabsList>
                        <TabsTrigger value="chart" className="gap-1.5">
                            <Network className="h-3.5 w-3.5" aria-hidden />
                            Bagan
                        </TabsTrigger>
                        {access.showRankTab && (
                            <TabsTrigger value="rank" className="gap-1.5">
                                <ListOrdered className="h-3.5 w-3.5" aria-hidden />
                                Posisi & Rank
                            </TabsTrigger>
                        )}
                    </TabsList>
                    <TabsContent value="chart" className="mt-4">
                        <OrgChartPanel access={access} />
                    </TabsContent>
                    {access.showRankTab && (
                        <TabsContent value="rank" className="mt-4">
                            <RankPanel access={access} />
                        </TabsContent>
                    )}
                </Tabs>
            )}
        </div>
    );
}
