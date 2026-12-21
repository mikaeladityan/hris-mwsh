import { afterAll, expect, test } from "bun:test";
import { mkdirSync, mkdtempSync, rmSync, writeFileSync } from "node:fs";
import { tmpdir } from "node:os";
import { dirname, join } from "node:path";

// Fixtures live in a scratch folder under the OS temp dir, never under apps/ (flow §8.1).
// --root + --all scans every line of <root>/apps/web, so these tests need no git history.
const scratch = mkdtempSync(join(tmpdir(), "verify-greps-"));
afterAll(() => rmSync(scratch, { recursive: true, force: true }));

const script = join(import.meta.dir, "verify-greps.ts");

function run(files: Record<string, string>, ...flags: string[]) {
    const root = mkdtempSync(join(scratch, "case-"));
    for (const [path, content] of Object.entries(files)) {
        const full = join(root, "apps", "web", path);
        mkdirSync(dirname(full), { recursive: true });
        writeFileSync(full, content);
    }
    const result = Bun.spawnSync(["bun", script, "--root", root, "--all", ...flags]);
    return { code: result.exitCode, out: result.stdout.toString() };
}

const feature = (body: string) => ({ "src/features/x/components/x.tsx": `${body}\n` });

test("clean feature code passes", () => {
    const { code, out } = run(
        feature(`export const X = () => <div className="rounded-md border border-border bg-card text-muted-foreground" />;`),
    );
    expect(out).toContain("no hit");
    expect(code).toBe(0);
});

test.each([
    ["6a", `<div className="bg-slate-100" />`],
    ["6b", `<div className="bg-[#19293B]" />`],
    ["6b", `const c = "rgba(0, 0, 0, 0.5)";`],
    ["6c", `<select name="x" />`],
    ["6c", `<button onClick={go}>Go</button>`],
    ["6c", `<input type="date" />`],
    ["6c", `if (window.confirm("Hapus?")) remove();`],
    ["6c", `<span title="Info">i</span>`],
    ["6c", `<Button variant="ghost" title="Hapus baris" onClick={remove}>x</Button>`],
    ["6d", `loader: ({ context }) => context.queryClient.ensureQueryData(q.list())`],
    ["6e", `const data = await userListFn({ data: {} });`],
    ["6e", `fetch("/api/app/x")`],
    ["6f", `localStorage.setItem("authToken", t);`],
    ["6g", `<div className="rounded-xl" />`],
    ["6g", `<div className="rounded-[4px]" />`],
    ["6g", `<div className="bg-white text-black" />`],
    ["6h", "<span>{qty.toLocaleString()}</span>"],
    ["6h", "const f = new Intl.NumberFormat();"],
    ["6i", `<PopoverContent className="w-[--radix-popover-trigger-width] p-0" />`],
    ["6i", `<div className="min-w-[--sidebar-width]" />`],
])("%s flags %s", (id, body) => {
    const { code, out } = run(feature(body));
    expect(out).toContain(`[${id}]`);
    expect(code).toBe(1);
});

test("6i accepts the Tailwind 4 forms of a CSS variable value (L047)", () => {
    const { code, out } = run(feature(`<div className="w-(--radix-popover-trigger-width) min-w-[var(--x)] h-[calc(100dvh-4rem)]" style={{ width: "var(--radix-popover-trigger-width)" }} />`));
    expect(out).toContain("no hit");
    expect(code).toBe(0);
});

test("allowed shapes pass", () => {
    const { code } = run(
        feature(
            [
                `const label = "Cuti #123";`,
                `onConfirm(() => remove());`,
                `<div className="rounded-[calc(var(--radius)-5px)] rounded-[inherit] rounded-full bg-primary/10" />`,
                `void q.refetch();`,
                `<input type="file" className="hidden" />`,
                `<CardHeader title="Ringkasan" />`,
            ].join("\n"),
        ),
    );
    expect(code).toBe(0);
});

test("a service may call a server function", () => {
    const { code } = run({
        "src/features/x/x.service.ts": `export const list = async (): Promise<X> => unwrapBff(await xListFn({ data: {} }));\n`,
    });
    expect(code).toBe(0);
});

test("a server function factory and the file upload helper are not flagged", () => {
    const { code } = run({
        "src/features/x/x.functions.ts": `export const xListFn = createServerFn({ method: "GET" });\n`,
        "src/features/me/file-upload.ts": `const response = await fetch(path, { method: "POST" });\n`,
        "src/features/x/use.x.ts": `const q = useQuery({ queryKey: [], queryFn: () => 1 }); options.queryFn();\n`,
    });
    expect(code).toBe(0);
});

test("print builders and components/ui are exempt where the rule says so", () => {
    const { code } = run({
        "src/features/x/components/x-print.ts": "const css = `td{background:#f5f5f5}`; const t = `<table>`;\n",
        "src/components/ui/info-card.tsx": `export const C = () => <div className="rounded-xl" />;\n`,
    });
    expect(code).toBe(0);
});

test("--include-ui checks components/ui for 6g", () => {
    const { code, out } = run(
        { "src/components/ui/info-card.tsx": `export const C = () => <div className="rounded-xl" />;\n` },
        "--include-ui",
    );
    expect(out).toContain("[6g]");
    expect(code).toBe(1);
});

test("test files are exempt from storage and native checks", () => {
    const { code } = run({
        "src/test/x/x.test.tsx": `localStorage.setItem("session-pinning", "{}"); render(<button>x</button>);\n`,
    });
    expect(code).toBe(0);
});

test("default mode flags only lines added since the merge base", () => {
    const root = mkdtempSync(join(scratch, "git-"));
    const sh = (...args: string[]) => {
        const r = Bun.spawnSync(args, { cwd: root });
        if (r.exitCode !== 0) throw new Error(r.stderr.toString());
    };
    const file = join(root, "apps", "web", "src", "features", "x", "x.tsx");
    mkdirSync(dirname(file), { recursive: true });
    writeFileSync(file, `const legacy = <div className="bg-slate-100" />;\n`);
    sh("git", "init", "-q", "-b", "main");
    sh("git", "-c", "user.email=t@t", "-c", "user.name=t", "add", ".");
    sh("git", "-c", "user.email=t@t", "-c", "user.name=t", "commit", "-qm", "base");
    sh("git", "checkout", "-qb", "feature/x");

    const clean = Bun.spawnSync(["bun", script, "--root", root, "--base", "main"]);
    expect(clean.stdout.toString()).toContain("no hit");
    expect(clean.exitCode).toBe(0);

    writeFileSync(file, `const legacy = <div className="bg-slate-100" />;\nconst added = <div className="bg-red-500" />;\n`);
    writeFileSync(join(root, "apps", "web", "src", "features", "x", "y.tsx"), `const u = <select />;\n`);
    const dirty = Bun.spawnSync(["bun", script, "--root", root, "--base", "main"]);
    const out = dirty.stdout.toString();
    expect(out).toContain("x.tsx:2");
    expect(out).not.toContain("x.tsx:1");
    expect(out).toContain("[6c]");
    expect(dirty.exitCode).toBe(1);
});

// A repo with origin/main only; origin/staging is missing.
function repoWithoutStaging(branch: string) {
    const root = mkdtempSync(join(scratch, "base-"));
    const sh = (...args: string[]) => {
        const r = Bun.spawnSync(args, { cwd: root });
        if (r.exitCode !== 0) throw new Error(r.stderr.toString());
    };
    const file = join(root, "apps", "web", "src", "features", "x", "x.tsx");
    mkdirSync(dirname(file), { recursive: true });
    writeFileSync(file, `export const X = 1;\n`);
    sh("git", "init", "-q", "-b", "main");
    sh("git", "-c", "user.email=t@t", "-c", "user.name=t", "add", ".");
    sh("git", "-c", "user.email=t@t", "-c", "user.name=t", "commit", "-qm", "base");
    sh("git", "update-ref", "refs/remotes/origin/main", "HEAD");
    sh("git", "checkout", "-qb", branch);
    return root;
}

test("a staging-based branch stops when origin/staging is missing (flow §2.0.1)", () => {
    const root = repoWithoutStaging("feature/x");
    const result = Bun.spawnSync(["bun", script, "--root", root]);
    expect(result.exitCode).toBe(2);
    expect(result.stderr.toString()).toContain("origin/staging");
});

test("a local branch named origin/staging is never the base (full ref only)", () => {
    const root = repoWithoutStaging("feature/x");
    expect(Bun.spawnSync(["git", "branch", "origin/staging"], { cwd: root }).exitCode).toBe(0);
    const result = Bun.spawnSync(["bun", script, "--root", root]);
    expect(result.exitCode).toBe(2);
    expect(result.stderr.toString()).toContain("refs/remotes/origin/staging");
});

test("a local branch named refs/remotes/origin/staging is never the base (exact ref only)", () => {
    const root = repoWithoutStaging("feature/x");
    expect(Bun.spawnSync(["git", "branch", "refs/remotes/origin/staging"], { cwd: root }).exitCode).toBe(0);
    const result = Bun.spawnSync(["bun", script, "--root", root]);
    expect(result.exitCode).toBe(2);
    expect(result.stderr.toString()).toContain("refs/remotes/origin/staging");
});

test("a hotfix branch uses origin/main", () => {
    const root = repoWithoutStaging("hotfix/x");
    const result = Bun.spawnSync(["bun", script, "--root", root]);
    expect(result.stdout.toString()).toContain("no hit");
    expect(result.exitCode).toBe(0);
});

test("an explicit --base still works without origin/staging", () => {
    const root = repoWithoutStaging("feature/x");
    const result = Bun.spawnSync(["bun", script, "--root", root, "--base", "origin/main"]);
    expect(result.exitCode).toBe(0);
});
