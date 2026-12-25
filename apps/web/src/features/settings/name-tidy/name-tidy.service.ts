import * as parameterService from "../parameter/parameter.service";
import { NAME_TIDY_KEY, parseNameTidyValue, type NameTidyValue } from "./name-tidy.form";
import { loadNextVersion, type NextVersion } from "./name-tidy.next-version";

export interface NameTidySummary {
    /** The value of the version with the status Berlaku, or `null` when none exists or it breaks the shape. */
    current: NameTidyValue | null;
    /** True when an effective version exists but its value breaks the shape. */
    currentInvalid: boolean;
    next: NextVersion;
}

/**
 * The summary of the page: the effective version and the earliest scheduled version of the global scope (AC169, AC175).
 * The two reads are independent, so they run together.
 */
export async function loadSummary(): Promise<NameTidySummary> {
    const [effective, next] = await Promise.all([
        parameterService.listVersions(NAME_TIDY_KEY, { scope_level: "global", status: "effective", page: 1, take: 1 }),
        loadNextVersion(),
    ]);
    const first = effective.items[0];
    const current = first ? parseNameTidyValue(first.value) : null;
    return { current, currentInvalid: first !== undefined && current === null, next };
}
