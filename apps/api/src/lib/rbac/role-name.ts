export const ROLE_NAME_SEPARATOR = " · ";

/** A Role has no stored name. Its display name is "<Division name> · <Position name>" (spec §3 rule 3). */
export function roleDisplayName(division: { name: string }, position: { name: string }): string {
    return `${division.name}${ROLE_NAME_SEPARATOR}${position.name}`;
}
