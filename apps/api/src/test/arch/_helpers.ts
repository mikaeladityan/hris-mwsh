import { expect } from "bun:test";

/** Anything ArchUnitTS returns with a `.check()` method. */
export interface Checkable {
    check: (options?: { allowEmptyTests?: boolean }) => Promise<unknown[]>;
}

/**
 * Run an ArchUnitTS rule and assert zero violations.
 * `allowEmptyTests: false` => a selector matching no files becomes an
 * EmptyTestViolation, so typo'd globs fail loudly instead of passing green.
 */
export const expectNoViolations = async (rule: Checkable): Promise<void> => {
    const violations = await rule.check({ allowEmptyTests: false });
    expect(violations).toEqual([]);
};
