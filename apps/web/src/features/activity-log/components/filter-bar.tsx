import { Search, RotateCcw } from "lucide-react";
import { Card, CardContent } from "@/components/ui/card";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { SelectFilter } from "@/components/ui/form/select";
import { DateRangePickerFilter } from "@/components/ui/form/date-picker";
import { LOG_ACTIVITIES, type ActivityLogFilters, type LogActivity } from "../activity-log.schema";
import { useEffect, useState } from "react";

type Props = {
    filters: ActivityLogFilters;
    onChange: (next: ActivityLogFilters) => void;
    onSearchChange: (value: string) => void;
    onEmailChange: (value: string) => void;
    onReset: () => void;
};

export function ActivityLogFilterBar({
    filters,
    onChange,
    onSearchChange,
    onEmailChange,
    onReset,
}: Props) {
    const [dateDraft, setDateDraft] = useState<{
        from?: string;
        to?: string;
    }>({ from: filters.date_from, to: filters.date_to });
    const set = (patch: Partial<ActivityLogFilters>) => onChange({ ...filters, ...patch });
    const hasActiveFilters = Object.values(filters).some((v) => v !== undefined && v !== "");
    useEffect(() => {
        setDateDraft({ from: filters.date_from, to: filters.date_to });
    }, [filters.date_from, filters.date_to]);

    return (
        <Card className="border-border rounded-md shadow-none">
            <CardContent className="flex flex-col gap-4 p-4 md:p-6">
                <div className="grid grid-cols-1 gap-3 md:grid-cols-3">
                    <div className="relative">
                        <Search className="absolute left-3 top-1/2 size-4 -translate-y-1/2 text-muted-foreground" />
                        <Input
                            placeholder="Cari deskripsi..."
                            maxLength={100}
                            value={filters.search ?? ""}
                            onChange={(e) => onSearchChange(e.target.value)}
                            className="h-9 pl-9 text-xs"
                        />
                    </div>
                    <div className="relative">
                        <Search className="absolute left-3 top-1/2 size-4 -translate-y-1/2 text-muted-foreground" />
                        <Input
                            placeholder="Email"
                            maxLength={100}
                            value={filters.email ?? ""}
                            onChange={(e) => onEmailChange(e.target.value)}
                            className="h-9 pl-9 text-xs"
                        />
                    </div>
                    <SelectFilter
                        value={filters.activity}
                        onChange={(v) => set({ activity: v as LogActivity })}
                        onReset={() => set({ activity: undefined })}
                        options={LOG_ACTIVITIES.map((a) => ({ value: a, label: a }))}
                        placeholder="Aktivitas"
                    />
                </div>
                <div className="grid grid-cols-1 gap-3 md:grid-cols-3">
                    <div className="flex flex-col gap-1">
                        <Label
                            className="text-[10px] font-bold uppercase tracking-wider text-muted-foreground"
                        >
                            Rentang tanggal
                        </Label>
                        <DateRangePickerFilter
                            from={dateDraft.from}
                            to={dateDraft.to}
                            autoClose={false}
                            onChange={(range) => {
                                setDateDraft(range);
                                if (range.from && range.to) {
                                    set({ date_from: range.from, date_to: range.to });
                                } else if (!range.from && !range.to) {
                                    set({ date_from: undefined, date_to: undefined });
                                }
                            }}
                            placeholder="Pilih rentang tanggal"
                        />
                    </div>
                    <div className="flex items-end">
                        {hasActiveFilters ? (
                                <Button variant="ghost" size="sm" onClick={onReset} className="text-xs">
                                <RotateCcw className="size-3" /> Reset filter
                            </Button>
                        ) : null}
                    </div>
                </div>
            </CardContent>
        </Card>
    );
}
