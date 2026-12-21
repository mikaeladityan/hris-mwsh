import { describe, expect, test } from "bun:test";

import {
    LABELS,
    assignIssue,
    commentIssue,
    findByTitle,
    headerComment,
    issueCreatePayload,
    issueListPath,
    parseLogins,
    prCreateBase,
} from "./gh";

type Call = { method: string; path: string; body?: unknown };
const fakeApi = () => {
    const calls: Call[] = [];
    const api = async (method: string, path: string, body?: unknown): Promise<unknown> => {
        calls.push({ method, path, body });
        return {};
    };
    return { api, calls };
};

test("findByTitle returns the number of an item with the same title", () => {
    const items = [
        { number: 3, title: "T: be" },
        { number: 7, title: "T: fe" },
    ];
    expect(findByTitle(items, "T: fe")).toBe(7);
    expect(findByTitle(items, "T: docs")).toBeNull();
});

test("findByTitle skips pull requests in the issues list", () => {
    const items = [{ number: 9, title: "T: be", pull_request: {} }];
    expect(findByTitle(items, "T: be")).toBeNull();
});

test("headerComment stops at the first line that is not a comment", () => {
    const source = "#!/usr/bin/env bun\n// usage line\n// second\n\nimport x from 'y';\n// internal note\n";
    expect(headerComment(source)).toBe("usage line\nsecond");
});

describe("prCreateBase (flow §2.0.1)", () => {
    test("defaults to the PR base of the head branch", () => {
        expect(prCreateBase("feature/item-issuance")).toBe("staging");
        expect(prCreateBase("hotfix/auth-token-null")).toBe("main");
        expect(prCreateBase("staging")).toBe("main");
    });

    test("a back-merge from main defaults to staging (flow §2.0.1 item 3)", () => {
        expect(prCreateBase("main")).toBe("staging");
        expect(() => prCreateBase("main", "main")).toThrow("staging");
    });

    test("keeps an explicit base for a track PR into a job branch", () => {
        expect(prCreateBase("feature/x-be", "feature/x")).toBe("feature/x");
    });

    test("refuses a job branch into main", () => {
        expect(() => prCreateBase("feature/item-issuance", "main")).toThrow("staging");
    });
});

describe("issue assign (BR8, AC10)", () => {
    test("posts the logins to the assignees path of the issue", async () => {
        const { api, calls } = fakeApi();
        await assignIssue(api, "org/repo", "9", ["kujangga"]);
        expect(calls).toEqual([
            { method: "POST", path: "/repos/org/repo/issues/9/assignees", body: { assignees: ["kujangga"] } },
        ]);
    });

    test("parseLogins splits a comma list and trims it", () => {
        expect(parseLogins("a, b-c ,d")).toEqual(["a", "b-c", "d"]);
    });

    test("parseLogins refuses an empty list and an invalid login", () => {
        expect(() => parseLogins("")).toThrow("login");
        expect(() => parseLogins("a,,b")).toThrow("login");
        expect(() => parseLogins("a/../b")).toThrow("login");
    });
});

describe("issue comment (BR7, BR8, AC11)", () => {
    test("posts the file text to the comments path of the issue", async () => {
        const { api, calls } = fakeApi();
        await commentIssue(api, "org/repo", "9", "note.md", () => "Hand-off to @someone");
        expect(calls).toEqual([
            { method: "POST", path: "/repos/org/repo/issues/9/comments", body: { body: "Hand-off to @someone" } },
        ]);
    });

    test("a missing --body-file fails before any API call", async () => {
        const { api, calls } = fakeApi();
        await expect(commentIssue(api, "org/repo", "9", undefined, () => "x")).rejects.toThrow("--body-file");
        expect(calls).toEqual([]);
    });

    test("an empty comment file fails before any API call", async () => {
        const { api, calls } = fakeApi();
        await expect(commentIssue(api, "org/repo", "9", "note.md", () => "  \n")).rejects.toThrow("empty");
        expect(calls).toEqual([]);
    });
});

describe("issue create (BR6, BR8)", () => {
    test("adds assignees to the payload when given", () => {
        expect(issueCreatePayload({ title: "t", body: "b", milestone: "48", labels: ["position:SA"], assignees: ["a", "b"] })).toEqual({
            title: "t",
            body: "b",
            milestone: 48,
            labels: ["position:SA"],
            assignees: ["a", "b"],
        });
    });

    test("leaves out the milestone and the assignees when absent (Fast and Bug issue)", () => {
        expect(issueCreatePayload({ title: "t", body: "b", labels: [] })).toEqual({ title: "t", body: "b", labels: [] });
    });

    test("the duplicate lookup is per milestone, or over the issues without a milestone", () => {
        expect(issueListPath("org/repo", "48")).toBe("/repos/org/repo/issues?milestone=48&state=all&per_page=100");
        expect(issueListPath("org/repo")).toBe("/repos/org/repo/issues?milestone=none&state=all&per_page=100");
    });
});

describe("labels (BR6)", () => {
    test("LABELS holds one position label per position", () => {
        const names = LABELS.map((l) => l.name).filter((n) => n.startsWith("position:"));
        expect(names).toEqual(["position:SA", "position:ARC", "position:BE", "position:FE", "position:QA"]);
    });
});
