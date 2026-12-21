import * as React from "react";
import { CalendarIcon, ChevronLeftIcon, ChevronRightIcon } from "lucide-react";
import { format, setMonth, setYear } from "date-fns";
import { id } from "date-fns/locale";

import { cn } from "@/lib/utils";
import { Button } from "@/components/ui/button";
import { Popover, PopoverContent, PopoverTrigger } from "@/components/ui/popover";

const MONTHS = [
    "Jan", "Feb", "Mar", "Apr", "Mei", "Jun",
    "Jul", "Agu", "Sep", "Okt", "Nov", "Des",
];

type MonthValue = { month: number; year: number };

interface MonthRangePickerProps {
    from?: string;
    to?: string;
    onChange: (value: { from?: string; to?: string }) => void;
    placeholder?: string;
    className?: string;
    disabled?: boolean;
    minYear?: number;
    maxYear?: number;
}

function parsePeriod(m?: string): MonthValue | undefined {
    if (!m) return undefined;
    const [y, mo] = m.split("-").map(Number);
    if (!y || !mo || mo < 1 || mo > 12) return undefined;
    return { month: mo, year: y };
}

function formatPeriod(v: MonthValue): string {
    return `${v.year}-${String(v.month).padStart(2, "0")}`;
}

export function MonthRangePicker({
    from,
    to,
    onChange,
    placeholder = "Pilih Range Bulan",
    className,
    disabled,
    minYear = 2020,
    maxYear = 2030,
}: MonthRangePickerProps) {
    const fromParsed = parsePeriod(from);
    const toParsed = parsePeriod(to);
    const [selecting, setSelecting] = React.useState<"from" | "to">(from ? "to" : "from");
    const [viewYear, setViewYear] = React.useState(fromParsed?.year ?? new Date().getFullYear());
    const [open, setOpen] = React.useState(false);

    const displayText = React.useMemo(() => {
        if (!fromParsed) return placeholder;
        const fromDate = setYear(setMonth(new Date(), fromParsed.month - 1), fromParsed.year);
        const fromLabel = format(fromDate, "MMM yyyy", { locale: id });
        if (!toParsed) return `${fromLabel} - ...`;
        const toDate = setYear(setMonth(new Date(), toParsed.month - 1), toParsed.year);
        const toLabel = format(toDate, "MMM yyyy", { locale: id });
        return `${fromLabel} - ${toLabel}`;
    }, [fromParsed, toParsed, placeholder]);

    const handleMonthClick = (monthIndex: number) => {
        if (selecting === "from") {
            const newFrom = { month: monthIndex + 1, year: viewYear };
            const fromStr = formatPeriod(newFrom);
            if (to && fromStr > to) {
                onChange({ from: fromStr, to: fromStr });
            } else {
                onChange({ from: fromStr, to });
            }
            setSelecting("to");
            setViewYear(to ? parsePeriod(to)?.year ?? viewYear : viewYear);
        } else {
            const newTo = { month: monthIndex + 1, year: viewYear };
            const toStr = formatPeriod(newTo);
            if (from && toStr < from) {
                onChange({ from: toStr, to: toStr });
            } else {
                onChange({ from, to: toStr });
            }
            setSelecting("from");
            setOpen(false);
        }
    };

    const isFrom = (monthIndex: number) => {
        return from === formatPeriod({ month: monthIndex + 1, year: viewYear });
    };

    const isTo = (monthIndex: number) => {
        return to === formatPeriod({ month: monthIndex + 1, year: viewYear });
    };

    const isInRange = (monthIndex: number) => {
        if (!fromParsed || !toParsed) return false;
        const target = formatPeriod({ month: monthIndex + 1, year: viewYear });
        return target > formatPeriod(fromParsed) && target < formatPeriod(toParsed);
    };

    const handleReset = () => {
        onChange({ from: undefined, to: undefined });
        setSelecting("from");
        setOpen(false);
    };

    return (
        <Popover open={open} onOpenChange={setOpen}>
            <PopoverTrigger asChild>
                <Button
                    variant="outline"
                    className={cn(
                        "justify-start text-left font-medium h-9 px-3 text-[11px] border-border bg-card hover:bg-muted transition-colors shadow-none w-56",
                        !from && "text-muted-foreground",
                        className,
                    )}
                    disabled={disabled}
                >
                    <CalendarIcon className="mr-2 h-3.5 w-3.5 text-muted-foreground shrink-0" />
                    <span className="truncate capitalize text-foreground">{displayText}</span>
                </Button>
            </PopoverTrigger>
            <PopoverContent className="w-72 p-3" align="start">
                <div className="flex flex-col gap-1">
                    <div className="flex items-center justify-between mb-1">
                        <span className="text-[10px] font-black uppercase tracking-widest text-muted-foreground">
                            {selecting === "from" ? "Pilih Dari" : "Pilih Ke"}
                        </span>
                        <div className="flex items-center gap-0.5">
                            <Button variant="ghost" size="icon" className="h-6 w-6"
                                onClick={() => setViewYear(p => Math.max(minYear, p - 1))}
                                disabled={viewYear <= minYear}>
                                <ChevronLeftIcon className="h-3.5 w-3.5" />
                            </Button>
                            <span className="text-xs font-bold w-14 text-center">{viewYear}</span>
                            <Button variant="ghost" size="icon" className="h-6 w-6"
                                onClick={() => setViewYear(p => Math.min(maxYear, p + 1))}
                                disabled={viewYear >= maxYear}>
                                <ChevronRightIcon className="h-3.5 w-3.5" />
                            </Button>
                        </div>
                    </div>
                    <div className="grid grid-cols-3 gap-1.5">
                        {MONTHS.map((name, idx) => {
                            const selectedFrom = isFrom(idx);
                            const selectedTo = isTo(idx);
                            const inRange = isInRange(idx);
                            return (
                                <Button
                                    key={name}
                                    variant="ghost"
                                    size="sm"
                                    className={cn(
                                        "h-8 text-[11px] font-medium p-0 rounded-md",
                                        selectedFrom && "bg-primary text-primary-foreground font-bold rounded-r-none",
                                        selectedTo && "bg-primary text-primary-foreground font-bold rounded-l-none",
                                        selectedFrom && selectedTo && "rounded-md",
                                        !selectedFrom && !selectedTo && inRange && "bg-primary/10 text-primary font-semibold",
                                        selecting === "from" && !selectedFrom && !inRange && "hover:bg-muted",
                                        selecting === "to" && !selectedTo && !inRange && "hover:bg-muted",
                                    )}
                                    onClick={() => handleMonthClick(idx)}
                                >
                                    {name}
                                </Button>
                            );
                        })}
                    </div>
                    <div className="flex items-center justify-between mt-2 pt-2 border-t border-border">
                        <Button variant="ghost" size="sm" onClick={handleReset}
                            className="h-7 text-[10px] font-bold text-muted-foreground">
                            Reset
                        </Button>
                        <span className="text-[9px] text-muted-foreground">
                            Klik pertama = Dari, kedua = Ke
                        </span>
                    </div>
                </div>
            </PopoverContent>
        </Popover>
    );
}
