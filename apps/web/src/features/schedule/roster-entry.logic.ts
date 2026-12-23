import { mondayOnOrAfter } from "./work-hours.values";

/**
 * The first day of the next weekly period of a location (BR55): the Monday on or after the earliest valid date, which is the day after the
 * latest local date of the location. On a Wednesday that is the next Monday; the day before a Monday it is the Monday of tomorrow.
 */
export const nextPeriodStart = (earliestValidFrom: string): string => mondayOnOrAfter(earliestValidFrom);
