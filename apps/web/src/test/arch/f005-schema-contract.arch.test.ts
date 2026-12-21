import { Project } from "ts-morph";
import { describe, expect, test } from "vitest";
import { f005 } from "../../../scripts/conventions/f005-no-schema-mirror.js";

const check = (path: string, source: string) => {
    const project = new Project({ useInMemoryFileSystem: true });
    project.createSourceFile(path, source);
    return f005.check(project);
};

describe("F005: shared contracts stay at @hris/shared", () => {
    test("rejects schema re-exports from a service consumer", () => {
        const violations = check(
            "/repo/src/features/forecast/forecast.service.ts",
            `
                import { RequestForecastSchema } from "@hris/shared/forecast/forecast.schema";
                export { RequestForecastSchema };
            `,
        );

        expect(violations.map((violation) => violation.message)).toContain(
            "Service consumers must import shared schemas directly from @hris/shared, not re-export them",
        );
    });

    test("rejects named derivative request types exported by a service", () => {
        const violations = check(
            "/repo/src/features/forecast/forecast.service.ts",
            `
                import type { RequestForecastDTO } from "@hris/shared/forecast/forecast.schema";
                export type RunForecastBody = Pick<RequestForecastDTO, "horizon">;
            `,
        );

        expect(violations.map((violation) => violation.message)).toContain(
            "Keep derivative request/query types inline in consumer signatures; do not export named service aliases",
        );
    });

    test("rejects a local wire schema whose name does not use a DTO-pair prefix", () => {
        const violations = check(
            "/repo/src/features/rbac/permission/permission.schema.ts",
            `
                import { z } from "zod";
                export const PermissionCatalogSchema = z.array(z.object({ key: z.string() }));
            `,
        );
        expect(violations.map((item) => item.rule)).toContain("F005");
    });
});
