import { useMemo, useReducer, useState } from "react";
import { Link, useNavigate } from "@tanstack/react-router";
import { ChevronLeft } from "lucide-react";
import { Can } from "@/components/auth/can";
import { usePageTitle } from "@/components/providers/page-title";
import { Alert, AlertDescription, AlertTitle } from "@/components/ui/alert";
import { Button } from "@/components/ui/button";
import { Card, CardContent, CardFooter } from "@/components/ui/card";
import { Checkbox } from "@/components/ui/checkbox";
import { DatePickerField } from "@/components/ui/form/date-picker";
import { Input } from "@/components/ui/input";
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from "@/components/ui/select";
import { Skeleton } from "@/components/ui/skeleton";
import { StatusPill } from "@/components/ui/status-pill";
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from "@/components/ui/table";
import { Tabs, TabsContent, TabsList, TabsTrigger } from "@/components/ui/tabs";
import { useLookupLocations } from "@/features/settings/lookup/use.lookup";
import type { ResponseScheduleCycleDTO } from "@/lib/contract-types";
import { PERMISSIONS } from "@/shared/permissions";
import {
    cellsFromCycle,
    cycleDates,
    cycleProblems,
    cycleRecap,
    toCycleCreateRequest,
    toCycleReplaceRequest,
    weekDates,
    type CycleHeader,
} from "../cycle-form.values";
import { newAttemptKey } from "../attempt-key";
import { boardReducer, initialBoardState, type PaletteValue } from "../roster-board.cells";
import { useScheduleBoard, useScheduleCycle } from "../use.schedule";
import { useActionScheduleCycle } from "../use.schedule-cycle";
import { LeaveGuardDialog, useLeaveGuard } from "./leave-guard";
import { RosterGrid } from "./roster-grid";
import { RosterPalette } from "./roster-palette";

const MAX_WEEKS_OPTIONS = [1, 2, 3, 4, 5, 6, 7, 8];
const FIELD_LABELS: Record<string, string> = { name: "Nama", location_id: "Lokasi", weeks: "Jumlah Minggu", anchor_date: "Tanggal Mulai Minggu 1", members: "Anggota", cells: "Sel", form: "Siklus" };

interface BodyProps {
    cycle: ResponseScheduleCycleDTO | null;
    /** The account may write a Siklus (`schedule:roster:manage`); another account sees the read-only state (AC113). */
    canWrite: boolean;
}

function CycleFormBody({ cycle, canWrite }: BodyProps) {
    const navigate = useNavigate();
    const { create, replace } = useActionScheduleCycle();
    const locations = useLookupLocations({});
    const [header, setHeader] = useState<CycleHeader>({
        name: cycle?.name ?? "",
        location_id: cycle?.location.id ?? "",
        weeks: cycle?.weeks ?? 1,
        anchor_date: cycle?.anchor_date ?? "",
        members: cycle?.members.map((member) => member.id) ?? [],
    });
    const [state, dispatch] = useReducer(boardReducer, cycle, (value) => initialBoardState(value ? cellsFromCycle(value.cells, value.anchor_date) : new Map()));
    const [palette, setPalette] = useState<PaletteValue | null>(null);
    const [areaId, setAreaId] = useState<string | null>(null);
    const [week, setWeek] = useState("1");
    const [showProblems, setShowProblems] = useState(false);
    const [attempt] = useState(newAttemptKey);
    const [headerDirty, setHeaderDirty] = useState(false);

    // The board of the location at the anchor gives the member candidates, the shifts of the palette, and the Area WFA names.
    const board = useScheduleBoard({ location_id: header.location_id || undefined, period_start: header.anchor_date || undefined });
    const candidates = useMemo(() => {
        const map = new Map((board.data?.employees ?? []).map((employee) => [employee.id, employee]));
        cycle?.members.forEach((member) => map.has(member.id) || map.set(member.id, { id: member.id, name: member.name, employee_number: member.employee_number, division: null, pattern_type: null, arrangement_rule: null }));
        return [...map.values()];
    }, [board.data, cycle]);
    const memberRows = candidates.filter((employee) => header.members.includes(employee.id));
    const dates = useMemo(() => cycleDates(header.anchor_date, header.weeks), [header.anchor_date, header.weeks]);
    const problems = cycleProblems(header, state.cells);
    const dirty = headerDirty || state.history.length > 0;
    const guard = useLeaveGuard({ dirty, uncertain: false, saving: create.isPending || replace.isPending });
    const employeeTypes = useMemo(() => new Map(memberRows.map((employee) => [employee.id, { pattern_type: employee.pattern_type }])), [memberRows]);
    const recap = cycleRecap(state.cells, header.members, dates);
    const readOnly = !canWrite;

    const change = (patch: Partial<CycleHeader>) => {
        setHeader((current) => ({ ...current, ...patch }));
        setHeaderDirty(true);
    };

    const save = async () => {
        setShowProblems(true);
        if (problems.size > 0) return;
        const saved = cycle
            ? await replace.mutateAsync({ id: cycle.id, body: toCycleReplaceRequest(header, state.cells, cycle.row_version) }).catch(() => null)
            : await create.mutateAsync(toCycleCreateRequest(header, state.cells, attempt.keyFor(toCycleReplaceRequest(header, state.cells, 0)))).catch(() => null);
        if (!saved) return;
        attempt.reset();
        guard.leaving.current = true;
        void navigate({ to: "/schedule/cycles/$id", params: { id: saved.id } });
    };

    return (
        <div className="flex w-full flex-col gap-6">
            <Card className="rounded-md border-border shadow-none">
                <CardContent className="space-y-4 p-4 md:p-6">
                    <fieldset disabled={readOnly} className="grid gap-4 md:grid-cols-2">
                        <label className="space-y-1.5 text-xs font-bold text-muted-foreground">
                            Nama
                            <Input aria-label="Nama" value={header.name} maxLength={100} onChange={(event) => change({ name: event.target.value })} />
                        </label>
                        <div className="space-y-1.5">
                            <span className="block text-xs font-bold text-muted-foreground">Lokasi</span>
                            <Select value={header.location_id} onValueChange={(value) => change({ location_id: value })} disabled={cycle !== null}>
                                <SelectTrigger aria-label="Lokasi">
                                    <SelectValue placeholder="Pilih lokasi" />
                                </SelectTrigger>
                                <SelectContent>
                                    {(locations.data?.pages.flatMap((page) => page.items) ?? []).map((location) => (
                                        <SelectItem key={location.id} value={location.id}>
                                            {location.name}
                                        </SelectItem>
                                    ))}
                                </SelectContent>
                            </Select>
                        </div>
                        <div className="space-y-1.5">
                            <span className="block text-xs font-bold text-muted-foreground">Jumlah Minggu</span>
                            <Select value={String(header.weeks)} onValueChange={(value) => change({ weeks: Number(value) })}>
                                <SelectTrigger aria-label="Jumlah Minggu">
                                    <SelectValue />
                                </SelectTrigger>
                                <SelectContent>
                                    {MAX_WEEKS_OPTIONS.map((count) => (
                                        <SelectItem key={count} value={String(count)}>
                                            {`${count} minggu`}
                                        </SelectItem>
                                    ))}
                                </SelectContent>
                            </Select>
                        </div>
                        <div className="space-y-1.5">
                            <span className="block text-xs font-bold text-muted-foreground">Tanggal Mulai Minggu 1</span>
                            <DatePickerField aria-label="Tanggal Mulai Minggu 1" value={header.anchor_date} onChange={(value) => change({ anchor_date: value })} />
                        </div>
                    </fieldset>
                    <fieldset disabled={readOnly} className="space-y-2" aria-label="Anggota">
                        <span className="block text-xs font-bold text-muted-foreground">Anggota</span>
                        {header.location_id === "" || header.anchor_date === "" ? (
                            <p className="text-sm text-muted-foreground">Pilih lokasi dan tanggal mulai untuk memilih anggota.</p>
                        ) : board.isLoading ? (
                            <Skeleton className="h-16 w-full" />
                        ) : (
                            <ul className="grid gap-2 md:grid-cols-3">
                                {candidates.map((employee) => (
                                    <li key={employee.id} className="flex items-center gap-2 text-sm">
                                        <Checkbox
                                            id={`member-${employee.id}`}
                                            aria-label={employee.name}
                                            checked={header.members.includes(employee.id)}
                                            onCheckedChange={(checked) => change({ members: checked === true ? [...header.members, employee.id] : header.members.filter((id) => id !== employee.id) })}
                                        />
                                        <label htmlFor={`member-${employee.id}`}>{employee.name}</label>
                                    </li>
                                ))}
                            </ul>
                        )}
                    </fieldset>
                    {showProblems && problems.size > 0 && (
                        <Alert variant="destructive" role="alert">
                            <AlertTitle>Siklus belum bisa disimpan</AlertTitle>
                            <AlertDescription>
                                <ul className="list-disc pl-4">
                                    {[...problems].map(([field, message]) => (
                                        <li key={field}>{`${FIELD_LABELS[field] ?? field}: ${message}`}</li>
                                    ))}
                                </ul>
                            </AlertDescription>
                        </Alert>
                    )}
                </CardContent>
            </Card>

            {dates.length > 0 && memberRows.length > 0 && (
                <Card className="rounded-md border-border shadow-none">
                    <CardContent className="space-y-4 p-4 md:p-6">
                        {!readOnly && (
                            <RosterPalette
                                shifts={board.data?.shifts ?? []}
                                areas={board.data?.wfa_areas ?? []}
                                value={palette}
                                areaId={areaId}
                                canUndo={state.history.length > 0}
                                disabled={false}
                                onChange={(next) => setPalette(next && next.kind === "MODE" && next.mode === "WFA" ? { ...next, areaId } : next)}
                                onAreaChange={(next) => {
                                    setAreaId(next);
                                    setPalette((current) => (current && current.kind === "MODE" && current.mode === "WFA" ? { ...current, areaId: next } : current));
                                }}
                                onUndo={() => dispatch({ type: "undo" })}
                            />
                        )}
                        <Tabs value={week} onValueChange={setWeek}>
                            <TabsList>
                                {Array.from({ length: header.weeks }, (_, index) => index + 1).map((number) => (
                                    <TabsTrigger key={number} value={String(number)}>{`Minggu ${number}`}</TabsTrigger>
                                ))}
                            </TabsList>
                            {Array.from({ length: header.weeks }, (_, index) => index + 1).map((number) => (
                                <TabsContent key={number} value={String(number)}>
                                    <RosterGrid
                                        employees={memberRows}
                                        dates={weekDates(dates, number)}
                                        cells={state.cells}
                                        shifts={board.data?.shifts ?? []}
                                        areas={board.data?.wfa_areas ?? []}
                                        calendarDays={[]}
                                        findings={[]}
                                        palette={palette}
                                        readOnly={readOnly}
                                        onPaint={(keys, value) => dispatch({ type: "paint", keys, value, employees: employeeTypes })}
                                        onSetCell={(cellKeyValue, periods) => dispatch({ type: "setCell", key: cellKeyValue, periods })}
                                        onClearPalette={() => setPalette(null)}
                                    />
                                </TabsContent>
                            ))}
                        </Tabs>
                        <section aria-label="Rekap Siklus" className="space-y-2">
                            <h2 className="text-sm font-bold text-foreground">Rekap Siklus</h2>
                            <Table data-testid="cycle-recap">
                                <TableHeader>
                                    <TableRow>
                                        <TableHead>Karyawan</TableHead>
                                        <TableHead className="text-right">WFO</TableHead>
                                        <TableHead className="text-right">WFA</TableHead>
                                        <TableHead className="text-right">Libur</TableHead>
                                    </TableRow>
                                </TableHeader>
                                <TableBody>
                                    {recap.map((row) => (
                                        <TableRow key={row.employee_id}>
                                            <TableCell>{memberRows.find((employee) => employee.id === row.employee_id)?.name}</TableCell>
                                            <TableCell className="text-right tabular-nums">{row.wfo}</TableCell>
                                            <TableCell className="text-right tabular-nums">{row.wfa}</TableCell>
                                            <TableCell className="text-right tabular-nums">{row.off}</TableCell>
                                        </TableRow>
                                    ))}
                                </TableBody>
                            </Table>
                        </section>
                    </CardContent>
                </Card>
            )}

            <Card className="rounded-md border-border shadow-none">
                <CardFooter className="flex justify-end gap-2 p-4 md:px-6">
                    <Button type="button" variant="outline" onClick={() => void navigate({ to: "/schedule/cycles", search: { page: 1 } })} disabled={create.isPending || replace.isPending}>
                        Batal
                    </Button>
                    <Can perm={PERMISSIONS.schedule.rosterManage}>
                        <Button type="button" onClick={() => void save()} disabled={create.isPending || replace.isPending}>
                            {create.isPending || replace.isPending ? "Menyimpan..." : cycle ? "Simpan" : "Tambah Siklus"}
                        </Button>
                    </Can>
                </CardFooter>
            </Card>
            <LeaveGuardDialog guard={guard} uncertain={false} />
        </div>
    );
}

/** `/schedule/cycles/new` and `/schedule/cycles/$id`: the Siklus form (ui.md → Siklus). A missing Siklus answers a 404 message (AC113). */
export function CycleForm({ id, canWrite }: { id?: string; canWrite: boolean }) {
    usePageTitle(id ? "Siklus" : "Tambah Siklus");
    const cycle = useScheduleCycle(id);
    const { setActive } = useActionScheduleCycle();
    return (
        <div className="flex w-full flex-col gap-6">
            <div className="flex flex-col gap-1">
                <Link to="/schedule/cycles" search={{ page: 1 }} className="inline-flex items-center gap-1 text-xs font-medium text-muted-foreground hover:text-foreground">
                    <ChevronLeft aria-hidden className="size-4" /> Siklus
                </Link>
                <div className="flex flex-wrap items-center justify-between gap-2">
                    <h1 className="text-2xl font-bold tracking-tight md:text-[28px]">{id ? (cycle.data?.name ?? "Siklus") : "Tambah Siklus"}</h1>
                    {cycle.data && (
                        <div className="flex items-center gap-2">
                            <StatusPill className={cycle.data.active ? "border-success/25 bg-success/10 text-success" : "border-border bg-muted text-muted-foreground"}>{cycle.data.active ? "Aktif" : "Nonaktif"}</StatusPill>
                            <Can perm={PERMISSIONS.schedule.rosterManage}>
                                <Button type="button" variant="outline" size="sm" disabled={setActive.isPending} onClick={() => cycle.data && setActive.mutate({ id: cycle.data.id, active: !cycle.data.active })}>
                                    {cycle.data.active ? "Nonaktifkan" : "Aktifkan"}
                                </Button>
                            </Can>
                        </div>
                    )}
                </div>
            </div>
            {id === undefined ? (
                <CycleFormBody cycle={null} canWrite={canWrite} />
            ) : cycle.isLoading ? (
                <Skeleton className="h-64 w-full" />
            ) : cycle.isError || !cycle.data ? (
                <p className="text-sm text-muted-foreground">Siklus tidak ditemukan.</p>
            ) : (
                <CycleFormBody key={`${cycle.data.id}:${cycle.data.row_version}`} cycle={cycle.data} canWrite={canWrite} />
            )}
        </div>
    );
}
