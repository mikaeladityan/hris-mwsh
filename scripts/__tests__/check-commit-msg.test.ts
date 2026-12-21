import { expect, test } from "bun:test";

import { checkSubject } from "../check-commit-msg";

test("a Conventional Commits subject passes", () => {
    expect(checkSubject("docs(workflow): remove git hooks")).toBeNull();
    expect(checkSubject("feat(orders)!: T4 add cancel service")).toBeNull();
});

test("merge and revert subjects are skipped", () => {
    expect(checkSubject("Merge pull request #7 from a/b")).toBeNull();
    expect(checkSubject("Revert \"feat: x\"")).toBeNull();
});

test("a subject without a known type fails", () => {
    expect(checkSubject("update stuff")).not.toBeNull();
    expect(checkSubject("feature(x): y")).not.toBeNull();
});
