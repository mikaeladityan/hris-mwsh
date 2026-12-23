import { useState } from "react";
import { Link } from "@tanstack/react-router";
import { ChevronLeft, MoreHorizontal, Plus } from "lucide-react";
import { Can } from "@/components/auth/can";
import { usePageTitle } from "@/components/providers/page-title";
import { Button } from "@/components/ui/button";
import { Card, CardContent } from "@/components/ui/card";
import { DropdownMenu, DropdownMenuContent, DropdownMenuItem, DropdownMenuTrigger } from "@/components/ui/dropdown-menu";
import { Skeleton } from "@/components/ui/skeleton";
import { StatusPill } from "@/components/ui/status-pill";
import { formatCalendarDate } from "@/lib/utils";
import { PERMISSIONS } from "@/shared/permissions";
import { PATTERN_ACTIVE_LABELS, PATTERN_TYPE_LABELS } from "../schedule.labels";
import { useSchedulePattern } from "../use.schedule";
import { useActionSchedulePattern } from "../use.schedule-form";
import { currentVersion } from "../version-form.values";
import { PatternVersionContent } from "./pattern-version-content";
import { PatternVersionTable } from "./pattern-version-table";

const ACTIVE_STYLES = {
    true: "border-success/25 bg-success/10 text-success",
    false: "border-border bg-muted text-muted-foreground",
} as const;
const date = (value: string | undefined) => (value === undefined ? "—" : formatCalendarDate(new Date(`${value}T00:00:00Z`)));

function Fact({ label, children }: { label: string; children: React.ReactNode }) {
    return (
        <div className="space-y-0.5">
            <dt className="text-[10px] font-extrabold uppercase text-muted-foreground">{label}</dt>
            <dd className="text-sm text-foreground">{children}</dd>
        </div>
    );
}

/**
 * `/schedule/patterns/$id`: object page (schedule/ui.md → Detail pola; DS-F03). Header with the name, the type, and the status;
 * the key facts; the versions; the days or shifts of the selected version. `Tambah Versi` is the one primary action.
 */
export function PatternDetail({ id }: { id: string }) {
    usePageTitle("Detail Pola Kerja");
    const { data, isLoading, isError, refetch } = useSchedulePattern(id);
    const { setActive } = useActionSchedulePattern();
    const [pickedId, setPickedId] = useState<string | undefined>(undefined);

    if (isLoading) return <Skeleton data-testid="pattern-detail-skeleton" className="h-96 w-full" />;
    if (isError || !data) {
        return (
            <div className="flex flex-col items-center gap-3 py-10 text-center">
                <p className="text-sm font-semibold">Pola kerja gagal dimuat.</p>
                <Button variant="outline" size="sm" onClick={() => void refetch()}>
                    Coba lagi
                </Button>
            </div>
        );
    }

    const current = currentVersion(data.versions);
    const next = [...data.versions].reverse().find((version) => version.status === "UPCOMING");
    const selected = data.versions.find((version) => version.id === (pickedId ?? current?.id ?? data.versions[0]?.id));

    return (
        <div className="flex w-full flex-col gap-6">
            <div className="flex flex-col gap-1">
                <Link to="/schedule/patterns" search={{ page: 1 }} className="inline-flex items-center gap-1 text-xs font-medium text-muted-foreground hover:text-foreground">
                    <ChevronLeft aria-hidden className="size-4" /> Pola Kerja
                </Link>
                <div className="flex flex-wrap items-center justify-between gap-2">
                    <div className="flex items-center gap-3">
                        <h1 className="text-2xl font-bold tracking-tight md:text-[28px]">Pola Kerja: {data.name}</h1>
                        <StatusPill className={ACTIVE_STYLES[`${data.active}`]}>{PATTERN_ACTIVE_LABELS[`${data.active}`]}</StatusPill>
                    </div>
                    <Can perm={PERMISSIONS.schedule.manage}>
                        <div className="flex items-center gap-2">
                            <DropdownMenu>
                                <DropdownMenuTrigger asChild>
                                    <Button type="button" variant="outline" size="sm">
                                        Lainnya <MoreHorizontal aria-hidden className="size-4" />
                                    </Button>
                                </DropdownMenuTrigger>
                                <DropdownMenuContent align="end">
                                    <DropdownMenuItem disabled={setActive.isPending} onSelect={() => setActive.mutate({ id: data.id, active: !data.active })}>
                                        {data.active ? "Nonaktifkan" : "Aktifkan"}
                                    </DropdownMenuItem>
                                </DropdownMenuContent>
                            </DropdownMenu>
                            <Button asChild>
                                <Link to="/schedule/patterns/$id/versions/new" params={{ id: data.id }}>
                                    <Plus aria-hidden className="size-4" /> Tambah Versi
                                </Link>
                            </Button>
                        </div>
                    </Can>
                </div>
            </div>

            <Card className="rounded-md border-border shadow-none">
                <CardContent className="space-y-6 p-4 md:p-6">
                    <dl className="grid grid-cols-2 gap-4 md:grid-cols-4">
                        <Fact label="Perusahaan">{data.company.name}</Fact>
                        <Fact label="Tipe">{PATTERN_TYPE_LABELS[data.pattern_type]}</Fact>
                        <Fact label="Versi Berlaku">{date(current?.valid_from)}</Fact>
                        <Fact label="Versi Berikutnya">{date(next?.valid_from)}</Fact>
                    </dl>

                    <section className="space-y-2 border-t border-border pt-4">
                        <h2 className="text-sm font-bold text-foreground">Versi</h2>
                        <PatternVersionTable patternId={data.id} versions={data.versions} selectedId={selected?.id} onSelect={setPickedId} />
                    </section>

                    {selected && (
                        <section className="space-y-2 border-t border-border pt-4">
                            <h2 className="text-sm font-bold text-foreground">{data.pattern_type === "SHIFT" ? "Shift" : "Jadwal per Hari"} Versi {selected.version_no}</h2>
                            <PatternVersionContent version={selected} type={data.pattern_type} />
                        </section>
                    )}
                </CardContent>
            </Card>
        </div>
    );
}
