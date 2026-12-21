import { test, expect } from "bun:test";
import { Project } from "ts-morph";
import { r002 } from "../../../scripts/conventions/r002-log-activity.js";

const withFiles = (route: string, controller: string): Project => {
    const p = new Project({ useInMemoryFileSystem: true });
    p.createSourceFile("src/modules/application/user/user.route.ts", route);
    p.createSourceFile("src/modules/application/user/user.controller.ts", controller);
    return p;
};

const ROUTE = `const r: any = {};
r.post("/", createHandler);
r.get("/", listHandler);`;

test("R002: passes when mutation handler calls logActivity", () => {
    const p = withFiles(
        ROUTE,
        `export const createHandler = async (c: any) => {
            await svc.create();
            await logActivity(c, "CREATE", "x");
            return ApiResponse.sendSuccess(c, {}, 201);
        };
        export const listHandler = async (c: any) => ApiResponse.sendSuccess(c, []);`,
    );
    expect(r002.check(p)).toEqual([]);
});

test("R002: flags mutation handler missing logActivity", () => {
    const p = withFiles(
        ROUTE,
        `export const createHandler = async (c: any) =>
            ApiResponse.sendSuccess(c, {}, 201);
        export const listHandler = async (c: any) => ApiResponse.sendSuccess(c, []);`,
    );
    const v = r002.check(p);
    expect(v).toHaveLength(1);
    expect(v[0]!.message).toContain("createHandler");
});

test("R002: ignores GET handlers", () => {
    const p = withFiles(
        ROUTE,
        `export const createHandler = async (c: any) => {
            await logActivity(c, "CREATE", "x");
            return ApiResponse.sendSuccess(c, {}, 201);
        };
        export const listHandler = async (c: any) => ApiResponse.sendSuccess(c, []);`,
    );
    // listHandler is GET and has no logActivity — must NOT be flagged.
    expect(r002.check(p)).toEqual([]);
});

test("R002: detects function-declaration handlers (not just arrow consts)", () => {
    const p = withFiles(
        `const r: any = {};\nr.post("/", createHandler);`,
        `export async function createHandler(c: any) {
            return ApiResponse.sendSuccess(c, {}, 201);
        }`,
    );
    const v = r002.check(p);
    expect(v).toHaveLength(1);
    expect(v[0]!.message).toContain("createHandler");
});

test("R002: exempt handlers (refreshHandler) are not flagged", () => {
    const p = withFiles(
        `const r: any = {};\nr.post("/refresh", refreshHandler);`,
        `export async function refreshHandler(c: any) {
            return ApiResponse.sendSuccess(c, {}, 200);
        }`,
    );
    expect(r002.check(p)).toEqual([]);
});

const FACTORY_ROUTE = `import { createHandlers, executeHandler } from "./user.controller.js";
const r: any = {};
const fgHandlers = createHandlers("FG");
r.post("/save", fgHandlers.save);
r.post("/execute", executeHandler("FG"));`;

test("R002: flags a handler from a factory object (fgHandlers.save) without logActivity", () => {
    const p = withFiles(
        FACTORY_ROUTE,
        `export const createHandlers = (type: string) => ({
            save: async (c: any) => ApiResponse.sendSuccess(c, { type }, 200),
        });
        export const executeHandler = (type: string) => async (c: any) => {
            await logActivity(c, "CREATE", type);
            return ApiResponse.sendSuccess(c, {}, 202);
        };`,
    );

    const v = r002.check(p);

    expect(v.map((item) => item.message)).toEqual([expect.stringContaining("fgHandlers.save")]);
});

test("R002: flags a handler factory call (executeHandler(\"FG\")) without logActivity", () => {
    const p = withFiles(
        FACTORY_ROUTE,
        `export const createHandlers = (type: string) => ({
            save: async (c: any) => {
                await logActivity(c, "CREATE", type);
                return ApiResponse.sendSuccess(c, {}, 200);
            },
        });
        export const executeHandler = (type: string) => async (c: any) => ApiResponse.sendSuccess(c, { type }, 202);`,
    );

    const v = r002.check(p);

    expect(v.map((item) => item.message)).toEqual([expect.stringContaining("executeHandler")]);
});

test("R002: passes factory handlers that call logActivity", () => {
    const p = withFiles(
        FACTORY_ROUTE,
        `export const createHandlers = (type: string) => ({
            save: async (c: any) => {
                await logActivity(c, "CREATE", type);
                return ApiResponse.sendSuccess(c, {}, 200);
            },
        });
        export const executeHandler = (type: string) => async (c: any) => {
            await logActivity(c, "CREATE", type);
            return ApiResponse.sendSuccess(c, {}, 202);
        };`,
    );

    expect(r002.check(p)).toEqual([]);
});

test("R002: keeps the exemption for a preview factory call (previewHandler(\"FG\"))", () => {
    const p = withFiles(
        `import { previewHandler } from "./user.controller.js";\nconst r: any = {};\nr.post("/preview", previewHandler("FG"));`,
        `export const previewHandler = (type: string) => async (c: any) => ApiResponse.sendSuccess(c, { type }, 200);`,
    );

    expect(r002.check(p)).toEqual([]);
});

test("R002: checks the handler a factory returns, not a logActivity call elsewhere in the factory", () => {
    const p = withFiles(
        `import { executeHandler } from "./user.controller.js";\nconst r: any = {};\nr.post("/execute", executeHandler("FG"));`,
        `export const executeHandler = (type: string) => {
            const audit = async (c: any) => logActivity(c, "CREATE", type);
            return async (c: any) => ApiResponse.sendSuccess(c, { type, audit }, 202);
        };`,
    );

    const v = r002.check(p);

    expect(v.map((item) => item.message)).toEqual([expect.stringContaining("executeHandler")]);
});

test("R002: follows a factory that returns a named handler declared outside it", () => {
    const p = withFiles(
        `import { executeHandler } from "./user.controller.js";\nconst r: any = {};\nr.post("/execute", executeHandler("FG"));`,
        `const execute = async (c: any) => {
            await logActivity(c, "CREATE", "x");
            return ApiResponse.sendSuccess(c, {}, 202);
        };
        export const executeHandler = (_type: string) => execute;`,
    );

    expect(r002.check(p)).toEqual([]);
});

test("R002: checks every handler a factory can return, including an early return", () => {
    const p = withFiles(
        `import { executeHandler } from "./user.controller.js";\nconst r: any = {};\nr.post("/execute", executeHandler("FG"));`,
        `export const executeHandler = (type: string) => {
            if (type === "RM") return async (c: any) => ApiResponse.sendSuccess(c, {}, 202);
            return async (c: any) => {
                await logActivity(c, "CREATE", type);
                return ApiResponse.sendSuccess(c, {}, 202);
            };
        };`,
    );

    const v = r002.check(p);

    expect(v.map((item) => item.message)).toEqual([expect.stringContaining("executeHandler")]);
});

test("R002: passes a factory whose every return is a handler that logs", () => {
    const p = withFiles(
        `import { executeHandler } from "./user.controller.js";\nconst r: any = {};\nr.post("/execute", executeHandler("FG"));`,
        `export const executeHandler = (type: string) => {
            if (type === "RM") return async (c: any) => { await logActivity(c, "CREATE", "rm"); return ApiResponse.sendSuccess(c, {}, 202); };
            return async (c: any) => { await logActivity(c, "CREATE", type); return ApiResponse.sendSuccess(c, {}, 202); };
        };`,
    );

    expect(r002.check(p)).toEqual([]);
});
