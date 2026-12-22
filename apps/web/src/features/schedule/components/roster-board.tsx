import { useMemo, useReducer, useRef, useState } from "react";
import { Link, useNavigate } from "@tanstack/react-router";
import { ChevronLeft, ChevronRight } from "lucide-react";
import { Can } from "@/components/auth/can";
import { usePageTitle } from "@/components/providers/page-title";
import { Alert, AlertDescription, AlertTitle } from "@/components/ui/alert";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from "@/components/ui/select";
import { Skeleton } from "@/components/ui/skeleton";
import { StatusPill } from "@/components/ui/status-pill";
import { useIsMobile } from "@/hooks/use-mobile";
import type { ResponseScheduleBoardDTO } from "@/lib/contract-types";
import { formatCalendarDate } from "@/lib/utils";
import { PERMISSIONS } from "@/shared/permissions";
import { boardReducer, cellsFromEntries, datesOf, initialBoardState, skippedRows, toEntryInputs, type PaletteValue } from "../roster-board.cells";
import { ROSTER_STATUS_LABELS } from "../schedule.labels";
import { useScheduleBoard } from "../use.schedule";
import { useActionScheduleBoardSave } from "../use.schedule-board";
import { LeaveGuardDialog, useLeaveGuard } from "./leave-guard";
import { RosterDayView } from "./roster-day-view";
import { RosterFindings } from "./roster-findings";
import { RosterGrid } from "./roster-grid";
import { RosterPalette } from "./roster-palette";

const ALL_DIVISIONS = "all";
const STALE_MESSAGE = "Jadwal tim ini diubah orang lain. Muat ulang baris tersebut, lalu ubah lagi.";
const addDays = (date: string, days: number): string => new Date(Date.parse(`${date}T00:00:00Z`) + days * 86_400_000).toISOString().slice(0, 10);
const longDate = (date: string) => formatCalendarDate(new Date(`${date}T00:00:00Z`));

interface EditorProps {
    board: ResponseScheduleBoardDTO;
    locationId: string;
    onReload: () => void;
    onMove: (periodStart: string) => void;
}

/** The editor of one loaded board. The page remounts it with a new `key` when the saved board changes, so the local cells start from the saved ones. */
function RosterBoardEditor({ board, locationId, onReload, onMove }: EditorProps) {
    const navigate = useNavigate();
    const isMobile = useIsMobile();
    const { save } = useActionScheduleBoardSave();
    const [state, dispatch] = useReducer(boardReducer, board.entries, (entries) => initialBoardState(cellsFromEntries(entries)));
    const [palette, setPalette] = useState<PaletteValue | null>(null);
    const [areaId, setAreaId] = useState<string | null>(null);
    const [division, setDivision] = useState(ALL_DIVISIONS);
    const [query, setQuery] = useState("");
    const [stale, setStale] = useState(false);
    const [skipped, setSkipped] = useState(0);
    const keys = useRef({ create: crypto.randomUUID(), save: crypto.randomUUID() });

    const dates = useMemo(() => datesOf(board.period_start, board.period_end), [board.period_start, board.period_end]);
    const periodDays = dates.length;
    const filtered = division !== ALL_DIVISIONS || query.trim() !== "";
    const visible = useMemo(
        () =>
            board.employees.filter(
                (employee) =>
                    (division === ALL_DIVISIONS || employee.division?.id === division) &&
                    (query.trim() === "" || `${employee.name} ${employee.employee_number}`.toLowerCase().includes(query.trim().toLowerCase())),
            ),
        [board.employees, division, query],
    );
    const employeeTypes = useMemo(() => new Map(board.employees.map((employee) => [employee.id, { pattern_type: employee.pattern_type }])), [board.employees]);
    const divisions = useMemo(() => {
        const map = new Map<string, string>();
        board.employees.forEach((employee) => employee.division && map.set(employee.division.id, employee.division.name));
        return [...map];
    }, [board.employees]);
    const readOnly = board.status !== null && board.status !== "DRAFT";
    const dirty = state.history.length > 0;
    const guard = useLeaveGuard({ dirty, uncertain: false, saving: save.isPending });
    const findingCounts = { block: board.findings.filter((finding) => finding.severity === "BLOCK").length, warn: board.findings.filter((finding) => finding.severity === "WARN").length };

    const paint = (cellKeys: string[], value: PaletteValue) => {
        setSkipped(skippedRows(cellKeys, value, employeeTypes));
        dispatch({ type: "paint", keys: cellKeys, value, employees: employeeTypes });
    };

    const submit = async () => {
        const scopeIds = filtered ? new Set(visible.map((employee) => employee.id)) : undefined;
        const result = await save
            .mutateAsync({
                board: { id: board.id, row_version: board.row_version, period_start: board.period_start, location_id: locationId },
                entries: toEntryInputs(state.cells, scopeIds),
                keys: keys.current,
                scope: scopeIds ? { employee_ids: [...scopeIds], versions: [...scopeIds].map((id) => ({ employee_id: id, version: board.employee_versions[id] ?? "" })) } : undefined,
            })
            .catch((error: { status?: number; body?: unknown }) => {
                if (error.status === 409 && /STALE_SCOPE/.test(JSON.stringify(error.body ?? ""))) setStale(true);
                return null;
            });
        if (!result) return;
        guard.leaving.current = true;
        keys.current = { create: crypto.randomUUID(), save: crypto.randomUUID() };
        onReload();
    };

    return (
        <div className="flex w-full flex-col gap-4">
            <div className="flex flex-wrap items-center gap-2" data-testid="board-header">
                <StatusPill>{board.status ? ROSTER_STATUS_LABELS[board.status] : ROSTER_STATUS_LABELS.DRAFT}</StatusPill>
                {board.revision_no ? <span className="text-xs text-muted-foreground">{`Revisi ${board.revision_no}`}</span> : null}
                <span className="text-sm font-medium text-destructive">{`${findingCounts.block} Harus Diperbaiki`}</span>
                <span className="text-sm font-medium text-warning">{`${findingCounts.warn} Perlu Dicek`}</span>
            </div>

            <div className="flex flex-wrap items-center gap-2" data-testid="board-navigator">
                <Button type="button" variant="outline" size="sm" onClick={() => onMove(addDays(board.period_start, -periodDays))}>
                    <ChevronLeft aria-hidden className="size-4" /> Minggu sebelumnya
                </Button>
                <span className="text-sm font-medium tabular-nums">{`${longDate(board.period_start)} – ${longDate(board.period_end)}`}</span>
                <Button type="button" variant="outline" size="sm" onClick={() => onMove(addDays(board.period_start, periodDays))}>
                    Minggu berikutnya <ChevronRight aria-hidden className="size-4" />
                </Button>
            </div>

            <div className="flex flex-wrap items-center gap-2" data-testid="board-filters">
                <Select value={division} onValueChange={setDivision}>
                    <SelectTrigger className="h-9 w-48" aria-label="Divisi">
                        <SelectValue placeholder="Divisi" />
                    </SelectTrigger>
                    <SelectContent>
                        <SelectItem value={ALL_DIVISIONS}>Semua Divisi</SelectItem>
                        {divisions.map(([id, name]) => (
                            <SelectItem key={id} value={id}>
                                {name}
                            </SelectItem>
                        ))}
                    </SelectContent>
                </Select>
                <Input aria-label="Cari karyawan" placeholder="Cari karyawan" className="h-9 w-56" value={query} onChange={(event) => setQuery(event.target.value)} />
                {filtered && (
                    <Button
                        type="button"
                        variant="ghost"
                        size="sm"
                        onClick={() => {
                            setDivision(ALL_DIVISIONS);
                            setQuery("");
                        }}
                    >
                        Tampilkan Semua
                    </Button>
                )}
            </div>

            {stale && (
                <Alert variant="destructive" role="alert">
                    <AlertTitle>Jadwal diubah orang lain</AlertTitle>
                    <AlertDescription className="flex flex-wrap items-center gap-2">
                        {STALE_MESSAGE}
                        <Button type="button" size="sm" variant="outline" onClick={onReload}>
                            Muat Ulang Baris
                        </Button>
                    </AlertDescription>
                </Alert>
            )}
            {skipped > 0 && <p className="text-xs text-muted-foreground" role="status">{`${skipped} baris dilewati: pola kerja shift tidak memakai WFO atau WFA.`}</p>}

            <Can perm={PERMISSIONS.schedule.rosterManage}>
                {!readOnly && !isMobile && (
                    <RosterPalette
                        shifts={board.shifts}
                        areas={board.wfa_areas}
                        value={palette}
                        areaId={areaId}
                        canUndo={dirty}
                        disabled={false}
                        onChange={(next) => setPalette(next && next.kind === "MODE" && next.mode === "WFA" ? { ...next, areaId } : next)}
                        onAreaChange={(next) => {
                            setAreaId(next);
                            setPalette((current) => (current && current.kind === "MODE" && current.mode === "WFA" ? { ...current, areaId: next } : current));
                        }}
                        onUndo={() => dispatch({ type: "undo" })}
                    />
                )}
            </Can>

            {board.employees.length === 0 ? (
                <p className="text-sm text-muted-foreground">Belum ada karyawan di jadwal ini.</p>
            ) : isMobile ? (
                <RosterDayView
                    employees={visible}
                    dates={dates}
                    cells={state.cells}
                    shifts={board.shifts}
                    areas={board.wfa_areas}
                    readOnly={readOnly}
                    onSetCell={(key, periods) => dispatch({ type: "setCell", key, periods })}
                />
            ) : (
                <RosterGrid
                    employees={visible}
                    dates={dates}
                    cells={state.cells}
                    shifts={board.shifts}
                    areas={board.wfa_areas}
                    calendarDays={board.calendar_days}
                    findings={board.findings}
                    palette={palette}
                    readOnly={readOnly}
                    onPaint={paint}
                    onSetCell={(key, periods) => dispatch({ type: "setCell", key, periods })}
                    onClearPalette={() => setPalette(null)}
                />
            )}

            <RosterFindings findings={board.findings} employees={board.employees} />

            <div className="flex justify-end gap-2 border-t border-border pt-4">
                <Button type="button" variant="outline" onClick={() => void navigate({ to: "/schedule/patterns", search: { page: 1 } })} disabled={save.isPending}>
                    Batal
                </Button>
                <Can perm={PERMISSIONS.schedule.rosterManage}>
                    {!readOnly && (
                        <Button type="button" onClick={() => void submit()} disabled={save.isPending || !dirty}>
                            {save.isPending ? "Menyimpan..." : "Simpan Konsep"}
                        </Button>
                    )}
                </Can>
            </div>
            <LeaveGuardDialog guard={guard} uncertain={false} />
        </div>
    );
}

interface PageProps {
    locationId: string | undefined;
    periodStart: string | undefined;
}

/**
 * `/schedule/rosters/week`: the board of a location and a period start (BR54). A chain with no roster shows a blank board; the first
 * `Simpan Konsep` creates the Konsep. `Ajukan` and the state actions belong to the list task (T68).
 */
export function RosterBoard({ locationId, periodStart }: PageProps) {
    usePageTitle("Jadwal Mingguan");
    const navigate = useNavigate();
    const board = useScheduleBoard({ location_id: locationId, period_start: periodStart });

    return (
        <div className="flex w-full flex-col gap-4">
            <div className="flex flex-col gap-1">
                <Link to="/schedule/patterns" search={{ page: 1 }} className="inline-flex items-center gap-1 text-xs font-medium text-muted-foreground hover:text-foreground">
                    <ChevronLeft aria-hidden className="size-4" /> Jadwal Kerja
                </Link>
                <h1 className="text-2xl font-bold tracking-tight md:text-[28px]">{board.data ? `Jadwal Mingguan: ${board.data.location.name}, ${longDate(board.data.period_start)}` : "Jadwal Mingguan"}</h1>
            </div>
            {!locationId || !periodStart ? (
                <p className="text-sm text-muted-foreground">Pilih lokasi dan minggu untuk membuka jadwal.</p>
            ) : board.isLoading ? (
                <Skeleton className="h-64 w-full" />
            ) : board.isError || !board.data ? (
                <Alert variant="destructive">
                    <AlertTitle>Jadwal gagal dimuat</AlertTitle>
                    <AlertDescription className="flex items-center gap-2">
                        Coba muat ulang jadwal.
                        <Button type="button" size="sm" variant="outline" onClick={() => void board.refetch()}>
                            Coba Lagi
                        </Button>
                    </AlertDescription>
                </Alert>
            ) : (
                <RosterBoardEditor
                    // A new saved board (a save, a reload, another week) starts the local cells again.
                    key={`${board.data.id ?? "blank"}:${board.data.row_version ?? 0}:${board.data.period_start}:${board.dataUpdatedAt}`}
                    board={board.data}
                    locationId={locationId}
                    onReload={() => void board.refetch()}
                    onMove={(next) => void navigate({ to: "/schedule/rosters/week", search: { location_id: locationId, period_start: next } })}
                />
            )}
        </div>
    );
}
