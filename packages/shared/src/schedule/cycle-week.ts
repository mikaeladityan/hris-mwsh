// The week of a pattern cycle that a date falls in (BR61, AC141). The reader of the API and the form use the same rule:
// week = ((date - anchor) div 7) mod weeks + 1, with a floor division, so a date before the anchor also has a week.
// The rotation depends on the anchor and the date only, never on the month.

const MS_PER_DAY = 86_400_000;

const dayNumber = (date: string): number => Math.floor(new Date(`${date}T00:00:00Z`).getTime() / MS_PER_DAY);

/** The week (1 to `weeks`) of `date` in a cycle of `weeks` weeks that starts at the Monday `anchor`. `date` and `anchor` are `YYYY-MM-DD`. */
export const scheduleCycleWeekOf = (date: string, anchor: string | null | undefined, weeks: number): number => {
  if (weeks <= 1 || !anchor) return 1;
  const weeksSinceAnchor = Math.floor((dayNumber(date) - dayNumber(anchor)) / 7);
  return ((weeksSinceAnchor % weeks) + weeks) % weeks + 1;
};

/** The Monday of the week that holds `date` (the default anchor when the previous version has none). */
export const scheduleMondayOnOrBefore = (date: string): string => {
  const day = new Date(`${date}T00:00:00Z`);
  const isoWeekday = day.getUTCDay() === 0 ? 7 : day.getUTCDay();
  return new Date(day.getTime() - (isoWeekday - 1) * MS_PER_DAY).toISOString().slice(0, 10);
};
