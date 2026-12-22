import { Link } from "@tanstack/react-router";
import type { QuerySettingsParameterDetailSearchDTO } from "@hris/shared/settings/search.schema";
import { ChevronLeft } from "lucide-react";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { InfoField } from "@/components/ui/info-field";
import { Skeleton } from "@/components/ui/skeleton";
import { Tabs, TabsContent, TabsList, TabsTrigger } from "@/components/ui/tabs";
import { Can } from "@/components/auth/can";
import { PERMISSIONS } from "@/shared/permissions";
import { FeedError } from "@/features/settings/components/feed-state";
import { formatLimits } from "../parameter-value";
import { SCOPE_LEVEL_LABELS, VALUE_TYPE_LABELS } from "../parameter.labels";
import { useCancelVersionSlot, useParameterDetail } from "../use.parameter";
import { HistoryTable } from "./history-table";
import { VersionTable } from "./version-table";

type Search = QuerySettingsParameterDetailSearchDTO;

interface Props {
    paramKey: string;
    search: Search;
    onSearchChange: (patch: Partial<Search>) => void;
}

/** Parameter detail (`ui.md` → Detail): object page in display mode, tabs "Versi" and "Riwayat Perubahan". */
export function ParameterDetail({ paramKey, search, onSearchChange }: Props) {
    const detail = useParameterDetail(paramKey);
    // The cancel attempt lives here: this component stays mounted while the cancel dialog and the tabs hide (FS12).
    const cancelSlot = useCancelVersionSlot();

    if (detail.isLoading) return <Skeleton className="h-64 w-full" />;
    if (detail.isError || !detail.data) {
        return <FeedError message="Parameter gagal dimuat." onRetry={() => void detail.refetch()} />;
    }
    const entry = detail.data;

    return (
        <div className="flex w-full flex-col gap-5">
            <header className="flex flex-col gap-3">
                <Link to="/system-settings/parameters" className="inline-flex w-fit items-center gap-1 text-sm text-muted-foreground hover:text-foreground">
                    <ChevronLeft aria-hidden className="size-4" />
                    Parameter
                </Link>
                <div className="flex flex-wrap items-center justify-between gap-3">
                    <div className="flex flex-wrap items-center gap-2">
                        <h2 className="text-xl font-bold tracking-tight text-foreground">
                            <span className="font-mono">{entry.key}</span>
                        </h2>
                        <Badge variant="outline">{VALUE_TYPE_LABELS[entry.value_type]}</Badge>
                        {entry.sensitive && <Badge variant="secondary">Sensitif</Badge>}
                    </div>
                    <Can perm={PERMISSIONS.settings.manage}>
                        <Button asChild>
                            <Link to="/system-settings/parameters/$key/versions/new" params={{ key: entry.key }}>
                                + Tambah Versi
                            </Link>
                        </Button>
                    </Can>
                </div>
                <p className="text-sm text-muted-foreground">{[entry.name, entry.description].filter(Boolean).join(" — ")}</p>
            </header>

            <dl className="grid gap-4 rounded-md border border-border bg-card p-4 sm:grid-cols-2 lg:grid-cols-4">
                <InfoField label="Modul">{entry.owner_module}</InfoField>
                <InfoField label="Satuan">{entry.unit ?? "—"}</InfoField>
                <InfoField label="Batas">{formatLimits(entry.limits)}</InfoField>
                <InfoField label="Level Cakupan">{entry.scope_levels.map((level) => SCOPE_LEVEL_LABELS[level]).join(", ")}</InfoField>
            </dl>

            <Tabs value={search.section} onValueChange={(section) => onSearchChange({ section: section === "history" ? "history" : "versions" })}>
                <TabsList>
                    <TabsTrigger value="versions">Versi</TabsTrigger>
                    <TabsTrigger value="history">Riwayat Perubahan</TabsTrigger>
                </TabsList>
                <TabsContent value="versions">
                    <VersionTable detail={entry} search={search} onSearchChange={onSearchChange} cancelSlot={cancelSlot} />
                </TabsContent>
                <TabsContent value="history">
                    <HistoryTable paramKey={entry.key} unit={entry.unit} />
                </TabsContent>
            </Tabs>
        </div>
    );
}
