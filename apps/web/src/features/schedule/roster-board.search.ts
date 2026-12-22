const GUID = /^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/i;
const DATE = /^\d{4}-\d{2}-\d{2}$/;

export interface RosterBoardSearch {
    location_id?: string;
    period_start?: string;
}

/** The URL state of the grid (ui.md → List state in the URL). A value that does not fit is dropped. */
export const validateRosterBoardSearch = (search: Record<string, unknown>): RosterBoardSearch => ({
    ...(typeof search.location_id === "string" && GUID.test(search.location_id) ? { location_id: search.location_id } : {}),
    ...(typeof search.period_start === "string" && DATE.test(search.period_start) ? { period_start: search.period_start } : {}),
});
