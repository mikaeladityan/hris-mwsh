import * as parameterService from "../parameter/parameter.service";
import { NAME_TIDY_KEY } from "./name-tidy.form";

/** Page size of the scheduled versions: the API limit of `take` (`ui.md` → Summary "Versi berikutnya"). */
const TAKE = 100;
/** The API accepts `page × take` up to 10,000. */
const MAX_TOTAL = 10_000;
const GLOBAL = { scope_level: "global", status: "scheduled" } as const;

export type NextVersion = { kind: "none" } | { kind: "date"; effective_from: string } | { kind: "unknown" };

const NONE: NextVersion = { kind: "none" };
const UNKNOWN: NextVersion = { kind: "unknown" };

/**
 * The earliest start date of a scheduled version of the global scope (AC169). The endpoint orders versions by
 * `effective_from` descending, so the smallest date is on the last page. The page reads `total` with `take` 1, then the
 * last page of 100. The endpoint reads rows and total in two queries, so the page accepts the second answer only
 * when it is still the last page and holds exactly the rows that its own `total` promises. Otherwise it reads again
 * once with the new total. A second mismatch gives `unknown`.
 */
export async function loadNextVersion(): Promise<NextVersion> {
    const first = await parameterService.listVersions(NAME_TIDY_KEY, { ...GLOBAL, page: 1, take: 1 });
    let total = first.total;
    for (let attempt = 0; attempt < 2; attempt += 1) {
        if (total === 0) return NONE;
        if (total > MAX_TOTAL) return UNKNOWN;
        const page = Math.ceil(total / TAKE);
        const answer = await parameterService.listVersions(NAME_TIDY_KEY, { ...GLOBAL, page, take: TAKE });
        if (answer.total === 0) return NONE;
        const stillLast = Math.ceil(answer.total / TAKE) === page;
        if (stillLast && answer.items.length === answer.total - (page - 1) * TAKE) {
            const dates = answer.items.map((item) => item.effective_from).sort();
            return dates[0] === undefined ? UNKNOWN : { kind: "date", effective_from: dates[0] };
        }
        total = answer.total;
    }
    return UNKNOWN;
}
