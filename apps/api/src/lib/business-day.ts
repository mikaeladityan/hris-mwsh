// Calendar-day helpers in the business time zone (Asia/Jakarta).

export const MS_PER_DAY = 86_400_000;

const JAKARTA_DAY = new Intl.DateTimeFormat("en-CA", { timeZone: "Asia/Jakarta", year: "numeric", month: "2-digit", day: "2-digit" });

/** The Asia/Jakarta calendar day of a moment, as a UTC midnight date. */
export const jakartaDay = (moment: Date): Date => new Date(`${JAKARTA_DAY.format(moment)}T00:00:00.000Z`);

/** Whole Asia/Jakarta calendar days after the ETA; null when the ETA is missing or not passed. */
export const overdueDaysOf = (etaDate: Date | null, today: Date): number | null => {
    if (!etaDate) return null;
    const days = Math.round((today.getTime() - etaDate.getTime()) / MS_PER_DAY);
    return days > 0 ? days : null;
};
