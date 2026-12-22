const pad = (value: number) => String(value).padStart(2, "0");

/**
 * The last day of a contract that runs `months` months from `start` (BR18): the start date plus the months, minus one
 * day. A start day that the target month lacks moves to the month end first (31 Jan + 1 month is 28 Feb). The date is
 * a calendar date with no time zone, so no clock is read. HR may change the result; the server stores what it gets.
 */
export function addMonthsLastDay(start: string, months: number): string {
    const [year, month, day] = start.split("-").map(Number) as [number, number, number];
    const index = month - 1 + months;
    const targetYear = year + Math.floor(index / 12);
    const targetMonth = index % 12;
    const daysInMonth = new Date(Date.UTC(targetYear, targetMonth + 1, 0)).getUTCDate();
    const target = new Date(Date.UTC(targetYear, targetMonth, Math.min(day, daysInMonth)));
    target.setUTCDate(target.getUTCDate() - 1);
    return `${target.getUTCFullYear()}-${pad(target.getUTCMonth() + 1)}-${pad(target.getUTCDate())}`;
}
