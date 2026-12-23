import { describe, expect, test } from "bun:test";
import { join } from "node:path";
import { listOperations, readSpec } from "../scripts/lib.ts";

const ROOT = join(import.meta.dir, "..");

const PREFIX = "/api/app/schedule/assignments/import";
const IMPORT_PATHS = [
  { method: "GET", path: `${PREFIX}/template` },
  { method: "GET", path: `${PREFIX}/config` },
  { method: "POST", path: `${PREFIX}/preview` },
  { method: "POST", path: `${PREFIX}/execute` },
  { method: "GET", path: `${PREFIX}/status/{import_id}` },
];

type Schema = {
  enum?: string[];
  required?: string[];
  properties?: Record<string, unknown>;
  additionalProperties?: boolean;
  allOf?: Schema[];
};

describe("schedule assignment import contract (BR40 to BR45, AC86 to AC102)", async () => {
  const spec = await readSpec(join(ROOT, "openapi.bundled.yaml"));
  const operations = listOperations(spec);
  const schemas = spec.components?.schemas as Record<string, Schema>;
  const importOps = operations.filter((op) => op.path.startsWith(`${PREFIX}/`));

  test("the five import paths exist with their methods", () => {
    expect(importOps.map((op) => `${op.method} ${op.path}`).sort()).toEqual(
      IMPORT_PATHS.map((op) => `${op.method} ${op.path}`).sort(),
    );
  });

  test("each import path names schedule:manage and the 400, 401, 403, 404, 409, 413 responses (AC98)", () => {
    for (const op of importOps) {
      expect(op.permission, `${op.method} ${op.path}`).toBe("schedule:manage");
      const raw = (spec.paths[op.path] as Record<string, { responses: Record<string, unknown> }>)[op.method.toLowerCase()]!;
      for (const status of ["400", "401", "403", "404", "409", "413"]) {
        expect(Object.keys(raw.responses), `${op.method} ${op.path}`).toContain(status);
      }
    }
  });

  test("the execute request has import_id and no mode (BR40)", () => {
    const request = schemas.RequestScheduleAssignmentImportExecute ?? findRequest(spec, `${PREFIX}/execute`);
    expect(request).toBeDefined();
    expect(Object.keys(request!.properties ?? {})).toEqual(["import_id"]);
    expect(request!.required).toEqual(["import_id"]);
    expect(request!.additionalProperties).toBe(false);
  });

  test("the header enum has the six columns of BR41, in template order", () => {
    expect(schemas.ScheduleAssignmentImportHeader!.enum).toEqual([
      "COMPANY_CODE",
      "PATTERN_NAME",
      "TARGET_LEVEL",
      "TARGET",
      "VALID_FROM",
      "VALID_UNTIL",
    ]);
  });

  test("the state enum of the platform has four values", () => {
    expect(schemas.ImportRunState!.enum).toEqual(["queued", "active", "completed", "failed"]);
  });

  test("the typed result adds the closed count to the platform result (BR43)", () => {
    const result = schemas.ScheduleAssignmentImportResult!;
    const own = result.allOf!.find((part) => part.properties && "closed" in part.properties);
    expect(own?.required).toContain("closed");
  });
});

function findRequest(spec: Awaited<ReturnType<typeof readSpec>>, path: string): Schema | undefined {
  const post = (spec.paths[path] as { post: { requestBody: { content: Record<string, { schema: Schema }> } } }).post;
  return post.requestBody.content["application/json"]?.schema;
}
