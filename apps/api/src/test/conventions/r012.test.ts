import { test, expect } from "bun:test";
import { ModuleKind, ModuleResolutionKind, Project } from "ts-morph";
import { r012 } from "../../../scripts/conventions/r012-void-best-effort.js";

const project = (files: Record<string, string>): Project => {
    const p = new Project({
        useInMemoryFileSystem: true,
        compilerOptions: { module: ModuleKind.NodeNext, moduleResolution: ModuleResolutionKind.NodeNext },
    });
    for (const [path, code] of Object.entries(files)) p.createSourceFile(path, code);
    return p;
};

const CALLER = "/src/modules/application/stock/stock.service.ts";
const QUEUE = "/src/modules/application/stock/stock.queue.ts";
const add = "declare const raw: { add(n: string): Promise<void> };\nconst add = async (n: string): Promise<void> => raw.add(n);\n";

test("R012: passes when the callee awaits inside try/catch", () => {
    const p = project({
        [QUEUE]: add + "export async function enqueue(n: string): Promise<void> { try { await add(n); } catch { /* logged */ } }\n",
        [CALLER]: 'import { enqueue } from "./stock.queue.js";\nexport const run = () => { void enqueue("a"); };\n',
    });
    expect(r012.check(p)).toEqual([]);
});

test("R012: passes a call that ends in .catch", () => {
    const p = project({
        [CALLER]: add + "export const run = () => { void add('a').catch(() => undefined); };\n",
    });
    expect(r012.check(p)).toEqual([]);
});

test("R012: passes a transitive safe callee imported under another name", () => {
    const p = project({
        [QUEUE]:
            add +
            "export const safe = async (n: string): Promise<void> => { try { await add(n); } catch { /* logged */ } };\n" +
            "export const outer = async (n: string): Promise<void> => { await safe(n); };\n",
        [CALLER]: 'import { outer as enqueueLater } from "./stock.queue.js";\nexport const run = () => { void enqueueLater("a"); };\n',
    });
    expect(r012.check(p)).toEqual([]);
});

test("R012: passes a runBestEffort-style delegate", () => {
    const p = project({
        "/src/lib/best-effort.ts":
            "export async function runBestEffort(m: string, c: object, work: () => Promise<unknown>): Promise<void> {\n" +
            "  try { await work(); } catch { /* logged */ }\n}\n",
        [QUEUE]:
            add +
            'import { runBestEffort } from "../../../lib/best-effort.js";\n' +
            "export async function enqueue(n: string): Promise<void> { await runBestEffort('failed', { n }, () => add(n)); }\n",
        [CALLER]: 'import { enqueue } from "./stock.queue.js";\nexport const run = () => { void enqueue("a"); };\n',
    });
    expect(r012.check(p)).toEqual([]);
});

test("R012: passes a conditional when both branches are safe", () => {
    const p = project({
        [CALLER]:
            add +
            "const safe = async (n: string): Promise<void> => { try { await add(n); } catch { /* logged */ } };\n" +
            "export const run = (c: boolean) => { void (c ? safe('a') : add('b').catch(() => undefined)); };\n",
    });
    expect(r012.check(p)).toEqual([]);
});

test("R012: flags a bare async callee", () => {
    const p = project({
        [QUEUE]: add + "export async function enqueue(n: string): Promise<void> { await add(n); }\n",
        [CALLER]: 'import { enqueue } from "./stock.queue.js";\nexport const run = () => {\n  void enqueue("a");\n};\n',
    });
    const v = r012.check(p);
    expect(v.map((item) => item.line)).toEqual([3]);
    expect(v[0]!.rule).toBe("R012");
    expect(v[0]!.severity).toBe("error");
    expect(v[0]!.message).toContain("enqueue");
    expect(v[0]!.message).toContain("stock.service.ts:3");
});

test("R012: flags a conditional with one unsafe branch", () => {
    const p = project({
        [CALLER]:
            add +
            "const safe = async (n: string): Promise<void> => { try { await add(n); } catch { /* logged */ } };\n" +
            "export const run = (c: boolean) => { void (c ? safe('a') : add('b')); };\n",
    });
    const v = r012.check(p);
    expect(v).toHaveLength(1);
    expect(v[0]!.message).toContain("add");
});

test("R012: flags a transitive unsafe callee", () => {
    const p = project({
        [QUEUE]:
            add +
            "const inner = async (n: string): Promise<void> => { await add(n); };\n" +
            "export const outer = async (n: string): Promise<void> => { try { await Promise.resolve(); } catch { /* x */ } await inner(n); };\n",
        [CALLER]: 'import { outer } from "./stock.queue.js";\nexport const run = () => { void outer("a"); };\n',
    });
    expect(r012.check(p)).toHaveLength(1);
});

test("R012: flags an await inside the catch clause and a recursive cycle", () => {
    const p = project({
        [CALLER]:
            add +
            "async function a(n: string): Promise<void> { try { await add(n); } catch { await add('r'); } }\n" +
            "async function b(n: string): Promise<void> { await c(n); }\n" +
            "async function c(n: string): Promise<void> { await b(n); }\n" +
            "export const run = () => { void a('a'); void b('b'); };\n",
    });
    expect(r012.check(p)).toHaveLength(2);
});

test("R012: flags an unresolvable callee and ignores test files", () => {
    const p = project({
        [CALLER]: "declare const queue: { add(n: string): Promise<void> };\nexport const run = () => { void queue.add('a'); };\n",
        "/src/test/stock.test.ts": "declare const q: { add(n: string): Promise<void> };\nvoid q.add('a');\n",
    });
    expect(r012.check(p).map((item) => item.file)).toEqual(["/src/modules/application/stock/stock.service.ts"]);
});

test("R012: flags a callee whose catch rethrows, and an async throw outside a try", () => {
    const p = project({
        [QUEUE]:
            add +
            "export async function rethrow(n: string): Promise<void> { try { await add(n); } catch (e) { throw e; } }\n" +
            "export async function guard(n: string): Promise<void> { if (!n) throw new Error('x'); try { await add(n); } catch { /* logged */ } }\n",
        [CALLER]: 'import { rethrow, guard } from "./stock.queue.js";\nexport const run = () => { void rethrow("a"); void guard("b"); };\n',
    });
    expect(r012.check(p)).toHaveLength(2);
});

test("R012: passes a throw that a try/catch in the same callee covers", () => {
    const p = project({
        [QUEUE]:
            add +
            "export async function covered(n: string): Promise<void> { try { if (!n) throw new Error('x'); await add(n); } catch { /* logged */ } }\n",
        [CALLER]: 'import { covered } from "./stock.queue.js";\nexport const run = () => { void covered("a"); };\n',
    });
    expect(r012.check(p)).toEqual([]);
});

test("R012: flags a .catch handler that throws, and a .catch with no handler", () => {
    const p = project({
        [CALLER]:
            add +
            "export const run = () => {\n" +
            "  void add('a').catch(() => { throw new Error('x'); });\n" +
            "  void add('b').catch();\n" +
            "};\n",
    });
    expect(r012.check(p)).toHaveLength(2);
});

test("R012: passes .catch(handler).finally(cleanup) when both callbacks are safe", () => {
    const p = project({
        [CALLER]:
            add +
            "const logFailure = (e: unknown): void => { console.error(e); };\n" +
            "export const run = () => { void add('a').catch(logFailure).finally(() => undefined); };\n",
    });
    expect(r012.check(p)).toEqual([]);
});

test("R012: flags an async callee that returns an unhandled promise variable", () => {
    const p = project({
        [QUEUE]: add + "export async function enqueue(n: string): Promise<void> { const pending = add(n); return pending; }\n",
        [CALLER]: 'import { enqueue } from "./stock.queue.js";\nexport const run = () => { void enqueue("a"); };\n',
    });
    expect(r012.check(p)).toHaveLength(1);
});

test("R012: passes a returned non-promise value", () => {
    const p = project({
        [QUEUE]:
            "export async function enqueue(n: string): Promise<number> { try { await Promise.reject(n); } catch { /* logged */ } return n.length; }\n",
        [CALLER]: 'import { enqueue } from "./stock.queue.js";\nexport const run = () => { void enqueue("a"); };\n',
    });
    expect(r012.check(p)).toEqual([]);
});

test("R012: passes a .catch handler that returns a sync library call", () => {
    const p = project({
        [CALLER]:
            add +
            "declare const log: { error(m: string): void };\n" +
            "export const run = () => { void add('a').catch((e: unknown) => log.error(String(e))); };\n",
    });
    expect(r012.check(p)).toEqual([]);
});

test("R012: flags an async callee that calls a local sync function which throws, outside a try", () => {
    const p = project({
        [QUEUE]:
            add +
            "const check = (n: string): void => { if (!n) throw new Error('x'); };\n" +
            "const nested = (n: string): void => { check(n); };\n" +
            "export async function enqueue(n: string): Promise<void> { nested(n); try { await add(n); } catch { /* logged */ } }\n",
        [CALLER]: 'import { enqueue } from "./stock.queue.js";\nexport const run = () => { void enqueue("a"); };\n',
    });
    expect(r012.check(p)).toHaveLength(1);
});

test("R012: passes an async callee whose sync calls cannot throw or sit in a try", () => {
    const p = project({
        [QUEUE]:
            add +
            "const check = (n: string): void => { if (!n) throw new Error('x'); };\n" +
            "const label = (n: string): string => n.trim();\n" +
            "export async function enqueue(n: string): Promise<void> { label(n); try { check(n); await add(n); } catch { /* logged */ } }\n",
        [CALLER]: 'import { enqueue } from "./stock.queue.js";\nexport const run = () => { void enqueue("a"); };\n',
    });
    expect(r012.check(p)).toEqual([]);
});
