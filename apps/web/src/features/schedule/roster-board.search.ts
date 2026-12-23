const GUID = /^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/i;
const DATE = /^\d{4}-\d{2}-\d{2}$/;

/** The filter bar of the grid: the rows in view are the scope of every edit and save (BR60). */
export interface RosterBoardFilters {
    division_id?: string;
    cycle_id?: string;
    q?: string;
}

export interface RosterBoardSearch extends RosterBoardFilters {
    location_id?: string;
    period_start?: string;
}

/** The URL state of the grid (ui.md → List state in the URL). A value that does not fit is dropped. */
export const validateRosterBoardSearch = (search: Record<string, unknown>): RosterBoardSearch => ({
    ...(typeof search.location_id === "string" && GUID.test(search.location_id) ? { location_id: search.location_id } : {}),
    ...(typeof search.period_start === "string" && DATE.test(search.period_start) ? { period_start: search.period_start } : {}),
    ...(typeof search.division_id === "string" && GUID.test(search.division_id) ? { division_id: search.division_id } : {}),
    ...(typeof search.cycle_id === "string" && GUID.test(search.cycle_id) ? { cycle_id: search.cycle_id } : {}),
    ...(typeof search.q === "string" && search.q.trim() !== "" ? { q: search.q.slice(0, 100) } : {}),
});

/** True while any filter is on: the save then carries the scope (BR60). */
export const hasBoardFilter = (filters: RosterBoardFilters): boolean => Boolean(filters.division_id || filters.cycle_id || (filters.q ?? "").trim() !== "");
