import { Project } from "ts-morph";
import { describe, expect, test } from "vitest";
import { f005 } from "../../../scripts/conventions/f005-no-schema-mirror.js";

const check = (path: string, source: string) => {
    const project = new Project({ useInMemoryFileSystem: true });
    project.createSourceFile(path, source);
    return f005.check(project);
};

describe("F005: no wire schema copy in the web; wire types come from @hris/contract", () => {
    test("rejects an import of a Response or Param name from @hris/shared", () => {
        const violations = check(
            "/repo/src/features/rbac/role/role.service.ts",
            `
                import { ResponseRoleSchema } from "@hris/shared/rbac/role/role.schema";
                import type { ParamRoleDTO } from "@hris/shared/rbac/role/role.schema";
            `,
        );

        expect(violations.map((violation) => violation.message)).toEqual([
            "'ResponseRoleSchema' is a wire shape: import the generated type from @hris/contract (src/lib/contract-types.ts)",
            "'ParamRoleDTO' is a wire shape: import the generated type from @hris/contract (src/lib/contract-types.ts)",
        ]);
    });

    test("accepts a form schema import from @hris/shared and a generated type import", () => {
        const violations = check(
            "/repo/src/features/rbac/division/components/division-create-dialog.tsx",
            `
                import { RequestDivisionSchema } from "@hris/shared/rbac/division/division.schema";
                import type { ResponseDivisionDTO } from "@/lib/contract-types";
            `,
        );

        expect(violations).toEqual([]);
    });

    test("rejects a local Response schema as an error", () => {
        const violations = check(
            "/repo/src/features/rbac/role/role.schema.ts",
            `
                import { z } from "zod";
                export const ResponseRoleSchema = z.object({ id: z.string() });
            `,
        );

        expect(violations).toMatchObject([{ rule: "F005", severity: "error" }]);
    });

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
