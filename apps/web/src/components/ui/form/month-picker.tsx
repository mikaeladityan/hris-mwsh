
import * as React from "react";
import { format, setMonth, setYear } from "date-fns";
import { CalendarIcon, ChevronLeft, ChevronRight } from "lucide-react";
import { id } from "date-fns/locale";

import { cn } from "@/lib/utils";
import { Button } from "@/components/ui/button";
import { Popover, PopoverContent, PopoverTrigger } from "@/components/ui/popover";

interface MonthPickerProps {
    value?: { month: number; year: number };
    onChange: (value: { month: number; year: number }) => void;
    placeholder?: string;
    className?: string;
    disabled?: boolean;
    /** Latest selectable month. Later months and years are disabled. */
    max?: { month: number; year: number };
}

export function MonthPicker({
    value,
    onChange,
    placeholder = "Pilih Bulan",
    className,
    disabled,
    max,
}: MonthPickerProps) {
    const [viewYear, setViewYear] = React.useState(value?.year || new Date().getFullYear());

    const months = [
        "Januari", "Februari", "Maret", "April", "Mei", "Juni",
        "Juli", "Agustus", "September", "Oktober", "November", "Desember"
    ];

    const [open, setOpen] = React.useState(false);

    const handleMonthClick = (monthIndex: number) => {
        onChange({ month: monthIndex + 1, year: viewYear });
        setOpen(false);
    };

    const selectedDate = value ? setYear(setMonth(new Date(), value.month - 1), value.year) : null;

    return (
        <Popover open={open} onOpenChange={setOpen}>
            <PopoverTrigger asChild>
                <Button
                    variant={"outline"}
                    className={cn(
                        "w-full justify-start text-left font-medium h-9 px-3 text-[11px] border-border bg-card hover:bg-muted transition-colors shadow-none",
                        !value && "text-muted-foreground",
                        className
                    )}
                    disabled={disabled}
                >
                    <CalendarIcon className="mr-2 h-3.5 w-3.5 text-muted-foreground" />
                    {selectedDate ? (
                        <span className="text-foreground capitalize">
                            {format(selectedDate, "MMMM yyyy", { locale: id })}
                        </span>
                    ) : (
                        <span>{placeholder}</span>
                    )}
                </Button>
            </PopoverTrigger>
            <PopoverContent className="w-64 p-3" align="start">
                <div className="flex flex-col space-y-4">
                    <div className="flex items-center justify-between">
                        <Button
                            variant="outline"
                            size="icon"
                            className="h-7 w-7"
                            aria-label="Tahun sebelumnya"
                            onClick={() => setViewYear(prev => prev - 1)}
                        >
                            <ChevronLeft className="h-4 w-4" />
                        </Button>
                        <div className="text-sm font-bold">{viewYear}</div>
                        <Button
                            variant="outline"
                            size="icon"
                            className="h-7 w-7"
                            aria-label="Tahun berikutnya"
                            disabled={max !== undefined && viewYear >= max.year}
                            onClick={() => setViewYear(prev => prev + 1)}
                        >
                            <ChevronRight className="h-4 w-4" />
                        </Button>
                    </div>
                    <div className="grid grid-cols-3 gap-2">
                        {months.map((month, index) => {
                            const isAfterMax =
                                max !== undefined &&
                                (viewYear > max.year || (viewYear === max.year && index + 1 > max.month));
                            const isSelected = value?.month === index + 1 && value?.year === viewYear;
                            return (
                                <Button
                                    key={month}
                                    variant={isSelected ? "default" : "ghost"}
                                    className={cn(
                                        "h-9 text-[11px] font-medium p-0",
                                        isSelected && "bg-primary text-primary-foreground font-bold"
                                    )}
                                    disabled={isAfterMax}
                                    onClick={() => handleMonthClick(index)}
                                >
                                    {month.substring(0, 3)}
                                </Button>
                            );
                        })}
                    </div>
                </div>
            </PopoverContent>
        </Popover>
    );
}
