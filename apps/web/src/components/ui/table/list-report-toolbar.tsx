import { createContext, useContext, useRef, type MutableRefObject, type ReactNode } from "react";
import { ChevronDown, Ellipsis, RefreshCw, X } from "lucide-react";
import { Button } from "@/components/ui/button";
import { DropdownMenu, DropdownMenuContent, DropdownMenuItem, DropdownMenuTrigger } from "@/components/ui/dropdown-menu";
import { Popover, PopoverContent, PopoverTrigger } from "@/components/ui/popover";
import { Tooltip, TooltipContent, TooltipTrigger } from "@/components/ui/tooltip";
import { cn, formatNumber } from "@/lib/utils";

interface Props {
    entityLabel: string;
    title: string;
    total?: number;
    selectedCount: number;
    columnSettings?: ReactNode;
    /** The direct "CSV" and "Print PDF" buttons of the caller. They report all rows of the filter (BR3). */
    reports?: ReactNode;
    /** The items of the "Aksi" menu: the bulk actions of the screen only (BR4). Falsy hides "Aksi". */
    selectionMenu?: ReactNode;
    // Old FG and RM screens only (Known Deviation, docs/modules/item/ui-revisions/ui.md). New callers use selectionMenu.
    legacySelectedActions?: ReactNode;
    manageData?: ReactNode;
    trashAction?: ReactNode;
    /** Label of the routine reload. Defaults to "Muat Ulang" with the entity label. */
    reloadLabel?: string;
    showTableTools?: boolean;
    isFetching: boolean;
    onClearSelection: () => void;
    onRefresh: () => void;
}

type AfterMenuCloseRef = MutableRefObject<(() => void) | null>;

const AfterMenuCloseContext = createContext<AfterMenuCloseRef | null>(null);

/**
 * An "Aksi" item that opens a sheet or dialog. The action runs after the menu closes, so the focus
 * return of the menu does not take focus from the sheet (row-actions pattern).
 */
export function ToolbarMenuItem({ afterMenuClose, children }: { afterMenuClose: () => void; children: ReactNode }) {
    const pending = useContext(AfterMenuCloseContext);
    return (
        <DropdownMenuItem onSelect={() => {
            if (pending) pending.current = afterMenuClose;
            else afterMenuClose();
        }}>
            {children}
        </DropdownMenuItem>
    );
}

export function ListReportToolbar({
    entityLabel, title, total, selectedCount, columnSettings, reports, selectionMenu, legacySelectedActions,
    manageData, trashAction, reloadLabel, showTableTools = true, isFetching,
    onClearSelection, onRefresh,
}: Props) {
    const reloadText = reloadLabel ?? `Muat Ulang ${entityLabel}`;
    const pendingAfterClose = useRef<(() => void) | null>(null);
    const showSelectionMenu = showTableTools && selectedCount > 0 && Boolean(selectionMenu);
    return (
        <div role="group" aria-label={`Toolbar Daftar ${entityLabel}`} className="flex flex-wrap items-center justify-between gap-x-4 gap-y-2 py-2">
            <div className="flex flex-wrap items-center gap-x-4 gap-y-2">
                <h2 className="text-sm font-semibold text-foreground">
                    {title}
                    {!!total && <span className="ml-2 font-normal tabular-nums text-muted-foreground">({formatNumber(total)})</span>}
                </h2>
                <div role={selectedCount > 0 ? "group" : undefined}
                    aria-label={selectedCount > 0 ? "Aksi Baris Terpilih" : undefined}
                    className={cn("flex flex-wrap items-center gap-2", selectedCount > 0 && "sm:border-l sm:border-border sm:pl-4")}>
                    <span aria-live="polite" className="text-xs font-semibold tabular-nums text-primary">
                        {selectedCount > 0 && `${formatNumber(selectedCount)} terpilih`}
                    </span>
                    {selectedCount > 0 && (
                        <>
                            <Tooltip>
                                <TooltipTrigger asChild>
                                    <Button variant="ghost" size="xs" className="size-7 p-0 text-muted-foreground"
                                        aria-label="Batalkan Pilihan" onClick={onClearSelection}>
                                        <X aria-hidden="true" className="size-4" />
                                    </Button>
                                </TooltipTrigger>
                                <TooltipContent>Batalkan pilihan</TooltipContent>
                            </Tooltip>
                            {legacySelectedActions}
                            {showSelectionMenu && (
                                <DropdownMenu>
                                    <DropdownMenuTrigger asChild>
                                        <Button variant="outline" size="sm" className="gap-1 px-2 sm:px-3">
                                            Aksi <ChevronDown aria-hidden="true" className="size-3" />
                                        </Button>
                                    </DropdownMenuTrigger>
                                    <DropdownMenuContent align="end" onCloseAutoFocus={(event) => {
                                        const action = pendingAfterClose.current;
                                        if (!action) return;
                                        event.preventDefault();
                                        pendingAfterClose.current = null;
                                        action();
                                    }}>
                                        <AfterMenuCloseContext.Provider value={pendingAfterClose}>
                                            {selectionMenu}
                                        </AfterMenuCloseContext.Provider>
                                    </DropdownMenuContent>
                                </DropdownMenu>
                            )}
                        </>
                    )}
                </div>
            </div>

            <div
                role={showTableTools ? "group" : undefined}
                aria-label={showTableTools ? "Alat Tabel" : undefined}
                className="flex flex-wrap items-center gap-1.5 sm:gap-2 [&_[data-slot=column-settings-label]]:hidden xl:[&_[data-slot=column-settings-label]]:inline"
            >
                {showTableTools && (
                    <>
                        <Tooltip>
                            <TooltipTrigger asChild>
                                <Button variant="ghost" size="icon" className="hidden text-muted-foreground xl:inline-flex"
                                    disabled={isFetching} onClick={onRefresh} aria-label={isFetching ? `Memuat ${entityLabel}` : reloadText}>
                                    <RefreshCw aria-hidden="true" className={cn("size-4", isFetching && "motion-safe:animate-spin")} />
                                </Button>
                            </TooltipTrigger>
                            <TooltipContent>Muat ulang {entityLabel.toLowerCase()}</TooltipContent>
                        </Tooltip>
                        {columnSettings}
                        {reports}
                        <Popover>
                            <Tooltip>
                                <TooltipTrigger asChild>
                                    <PopoverTrigger asChild>
                                        <Button variant="outline" size="sm" aria-label="Lainnya"
                                            className={cn("px-2 sm:px-3", !manageData && "xl:hidden")}>
                                            <Ellipsis aria-hidden="true" /> <span className="hidden xl:inline">Lainnya</span>
                                        </Button>
                                    </PopoverTrigger>
                                </TooltipTrigger>
                                <TooltipContent>Aksi lainnya</TooltipContent>
                            </Tooltip>
                            <PopoverContent align="end" aria-label="Aksi Lainnya" className="grid w-52 gap-2 p-2">
                                <div className="grid gap-1 xl:hidden">
                                    <Button variant="ghost" size="sm" className="justify-start" disabled={isFetching} onClick={onRefresh}>
                                        <RefreshCw aria-hidden="true" /> {reloadText}
                                    </Button>
                                </div>
                                {manageData && (
                                    <div className="grid gap-1 [&>a]:justify-start [&>span>button]:w-full [&>span>button]:justify-start">
                                        <p className="px-3 text-xs font-semibold text-muted-foreground">Kelola Data</p>
                                        {manageData}
                                    </div>
                                )}
                            </PopoverContent>
                        </Popover>
                    </>
                )}
                {trashAction && (
                    <div role="group" aria-label="Aksi Sampah"
                        className={showTableTools ? "sm:border-l sm:border-border sm:pl-2" : undefined}>
                        {trashAction}
                    </div>
                )}
            </div>
        </div>
    );
}
