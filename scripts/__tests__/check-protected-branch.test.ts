import { describe, expect, test } from "bun:test";

import { validateBranch, validatePrBase, validatePush } from "../check-protected-branch";

const SHA = "a".repeat(40);
const ZERO = "0".repeat(40);
const push = (remoteRef: string) => `refs/heads/x ${SHA} ${remoteRef} ${ZERO}\n`;

test("push to main is refused", () => {
    expect(validatePush(push("refs/heads/main"))).toHaveLength(1);
});

test("every job-type prefix is accepted", () => {
    for (const prefix of ["feature", "bugfix", "hotfix", "refactor", "chore", "docs"]) {
        expect(validatePush(push(`refs/heads/${prefix}/short-name`))).toEqual([]);
    }
});

test("a branch without a job-type prefix is refused with the list of prefixes", () => {
    const errors = validatePush(push("refs/heads/my-change"));
    expect(errors).toHaveLength(1);
    expect(errors[0]).toContain("feature/");
});

test("a prefix without a kebab-case name is refused", () => {
    expect(validatePush(push("refs/heads/feature/"))).toHaveLength(1);
    expect(validatePush(push("refs/heads/feature/Stock_Transfer"))).toHaveLength(1);
});

test("tags and branch deletions skip the prefix check", () => {
    expect(validatePush(push("refs/tags/v1.0.0"))).toEqual([]);
    expect(validatePush(`(delete) ${ZERO} refs/heads/old-name ${SHA}\n`)).toEqual([]);
});

test("validateBranch checks a branch name without push input", () => {
    expect(validateBranch("main")).toHaveLength(1);
    expect(validateBranch("docs/skill-review-fixes")).toEqual([]);
    expect(validateBranch("my-change")).toHaveLength(1);
});

test("push to staging is refused like main", () => {
    expect(validatePush(push("refs/heads/staging"))).toHaveLength(1);
    expect(validateBranch("staging")).toHaveLength(1);
});

describe("validatePrBase (flow §2.0.1)", () => {
    test("main accepts only the staging release PR and hotfix branches", () => {
        expect(validatePrBase("staging", "main")).toEqual([]);
        expect(validatePrBase("hotfix/auth-token-null", "main")).toEqual([]);
        for (const head of ["feature/leave-request", "bugfix/x-y", "refactor/a", "chore/b", "docs/c"]) {
            const errors = validatePrBase(head, "main");
            expect(errors).toHaveLength(1);
            expect(errors[0]).toContain("staging");
        }
    });

    test("staging accepts job branches and the main back-merge, but not a hotfix", () => {
        for (const head of ["feature/leave-request", "bugfix/x-y", "refactor/a", "chore/b", "docs/c", "main"]) {
            expect(validatePrBase(head, "staging")).toEqual([]);
        }
        expect(validatePrBase("hotfix/auth-token-null", "staging")).toHaveLength(1);
    });

    test("a track PR into a job branch is not checked", () => {
        expect(validatePrBase("feature/leave-request-be", "feature/leave-request")).toEqual([]);
    });

    test("a protected head targets only the other protected branch", () => {
        expect(validatePrBase("staging", "feature/x")).toHaveLength(1);
        expect(validatePrBase("main", "feature/x")).toHaveLength(1);
        expect(validatePrBase("main", "main")).toHaveLength(1);
        expect(validatePrBase("staging", "staging")).toHaveLength(1);
    });
});
