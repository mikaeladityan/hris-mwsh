import { describe, expect, test } from "bun:test";
import { decideForEvent, decideJobs, parseNameList } from "../ci-changes.ts";

const all = { gate: true, api: true, web: true, migration: true };
const none = { gate: false, api: false, web: false, migration: false };

describe("CI path filter", () => {
    test("docs, skills, and agent config start no heavy job", () => {
        expect(
            decideJobs([
                "docs/team.md",
                ".agents/skills/start-feature/SKILL.md",
                ".agents/skills/lessons-learned/scripts/lessons.ts",
                ".claude/settings.json",
                ".gemini/settings.json",
                "AGENTS.md",
            ]),
        ).toEqual(none);
    });

    test("a non-Markdown file under docs/ is not exempt (code reads it)", () => {
        expect(decideJobs(["docs/integration/openapi.v1.json"])).toEqual({ ...all, migration: false });
    });

    test("Markdown under apps/ is not exempt", () => {
        expect(decideJobs(["apps/web/README.md"]).web).toBe(true);
        expect(decideJobs(["apps/api/docs/AUTH.md"]).api).toBe(true);
    });

    test("an empty change list starts no heavy job", () => {
        expect(decideJobs([])).toEqual(none);
    });

    test("a web-only change skips the backend jobs", () => {
        expect(decideJobs(["apps/web/src/features/po/po.service.ts"])).toEqual({
            gate: true,
            api: false,
            web: true,
            migration: false,
        });
    });

    test("an api-only change skips the frontend UI job and runs the migration job", () => {
        // Migration tests read service source (query-plan tests), so every apps/api change runs them.
        expect(decideJobs(["apps/api/src/modules/application/po/po.service.ts"])).toEqual({
            gate: true,
            api: true,
            web: false,
            migration: true,
        });
    });

    test("NUL-separated git output keeps paths with special characters unquoted", () => {
        const output = "apps/api/prisma/migrations/20261115000000_caf\u00e9/migration.sql\0docs/a b.md\0";
        const files = parseNameList(output);
        expect(files).toEqual(["apps/api/prisma/migrations/20261115000000_caf\u00e9/migration.sql", "docs/a b.md"]);
        expect(decideJobs(files).migration).toBe(true);
    });

    test("a path with trailing spaces is not trimmed into an exempt docs path", () => {
        const files = parseNameList("docs/fixture.md \0");
        expect(files).toEqual(["docs/fixture.md "]);
        expect(decideJobs(files)).toEqual({ ...all, migration: false });
    });

    test("a migration change runs the migration job", () => {
        for (const file of [
            "apps/api/prisma/schema.prisma",
            "apps/api/prisma/migrations/20261115000000_x/migration.sql",
            "apps/api/src/test/migration/forecast-database-contract.test.ts",
            "apps/api/package.json",
        ]) {
            expect(decideJobs([file])).toEqual({ gate: true, api: true, web: false, migration: true });
        }
    });

    test("fail-safe paths run every job", () => {
        for (const file of [
            ".github/workflows/sop-gate.yml",
            "package.json",
            "bun.lock",
            "tsconfig.base.json",
            "turbo.json",
            "packages/shared/src/po/po.schema.ts",
            "scripts/ci-changes.ts",
        ]) {
            expect(decideJobs([file])).toEqual(all);
        }
    });

    test("an unknown path runs every app job (denylist)", () => {
        expect(decideJobs(["some-new-root-config.yaml"])).toEqual({
            gate: true,
            api: true,
            web: true,
            migration: false,
        });
        expect(decideJobs(["scripts/check-parity.ts"]).gate).toBe(true);
    });

    test("docs mixed with code still runs the code jobs", () => {
        expect(decideJobs(["docs/x.md", "apps/web/src/a.ts"]).web).toBe(true);
    });

    test("a push or a missing base checks everything without reading the diff", () => {
        const fail = () => {
            throw new Error("diff must not be read");
        };
        expect(decideForEvent("push", "abc", fail)).toEqual(all);
        expect(decideForEvent("pull_request", undefined, fail)).toEqual(all);
        expect(decideForEvent("pull_request", "0000000000000000000000000000000000000000", fail)).toEqual(all);
        expect(decideForEvent("pull_request", "abc", () => ["docs/a.md"])).toEqual(none);
    });
});
