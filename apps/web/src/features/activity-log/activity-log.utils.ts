import type { QueryActivityLogDTO } from "./activity-log.schema";
import type { ActivityLogFilters } from "./activity-log.schema";

const toDate = (value?: string): Date | undefined => {
    if (!value) return undefined;
    const date = new Date(`${value}T00:00:00+07:00`);
    return Number.isNaN(date.getTime()) ? undefined : date;
};

const toDateTo = (value?: string): Date | undefined => {
    const date = toDate(value);
    if (!date) return undefined;
    date.setDate(date.getDate() + 1);
    return date;
};

export const buildActivityLogQueryParams = (
    filters: ActivityLogFilters,
    page: number,
    take: number,
): QueryActivityLogDTO | null => {
    if (filters.date_from && filters.date_to && filters.date_from > filters.date_to) {
        return null;
    }

    return {
        page,
        take,
        search: filters.search,
        email: filters.email,
        activity: filters.activity,
        date_from: toDate(filters.date_from),
        date_to: toDateTo(filters.date_to),
    };
};
