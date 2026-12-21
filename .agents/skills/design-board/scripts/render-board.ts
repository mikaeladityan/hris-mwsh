#!/usr/bin/env bun
// Render a design board into one local HTML file.
// Inputs (all optional, at least one): a board JSON with option cards, a module docs folder,
// a plan file. Mermaid and marked are inlined from assets/vendor, so the page works offline.
//
//   bun .agents/skills/design-board/scripts/render-board.ts \
//     [--board <path.json>] [--module <docs/modules/<m>>] [--doc <file.md>]... \
//     [--plan <docs/plans/<file>.md>] [--out <path.html>] [--open]
//
// Output default: .design-board/<topic>.html (gitignored).

import { closeSync, constants, existsSync, lstatSync, mkdirSync, openSync, readFileSync, readdirSync, realpathSync, renameSync, unlinkSync, writeSync } from "node:fs";
import { basename, dirname, join, relative, resolve, sep } from "node:path";
import { spawn } from "node:child_process";
import { fileURLToPath } from "node:url";
import { parsePlanGraph } from "./plan-graph.ts";
import { moduleDocOwner } from "./positions.ts";

const here = dirname(fileURLToPath(import.meta.url));
const assets = join(here, "..", "assets");
// The skill lives at <root>/.agents/skills/design-board; the default output goes to <root>/.design-board.
const repoRoot = resolve(here, "..", "..", "..", "..");

type Options = {
    board?: string;
    module?: string;
    docs: string[];
    plan?: string;
    out?: string;
    open: boolean;
};

const parseArgs = (argv: string[]): Options => {
    const options: Options = { docs: [], open: false };
    for (let i = 0; i < argv.length; i += 1) {
        const arg = argv[i];
        const next = (): string => {
            const value = argv[i + 1];
            if (value === undefined || value.startsWith("--")) {
                throw new Error(`${arg} needs a value`);
            }
            i += 1;
            return value;
        };
        switch (arg) {
            case "--board":
                options.board = next();
                break;
            case "--module":
                options.module = next();
                break;
            case "--doc":
                options.docs.push(next());
                break;
            case "--plan":
                options.plan = next();
                break;
            case "--out":
                options.out = next();
                break;
            case "--open":
                options.open = true;
                break;
            default:
                throw new Error(`unknown argument: ${arg}`);
        }
    }
    if (!options.board && !options.module && options.docs.length === 0 && !options.plan) {
        throw new Error("pass at least one of --board, --module, --doc, --plan");
    }
    return options;
};

const read = (path: string): string => {
    if (!existsSync(path)) {
        throw new Error(`file not found: ${path}`);
    }
    return readFileSync(path, "utf8");
};

// README first, then the UI-first design order (feature-design step 3), then anything else.
const DOC_ORDER = ["README.md", "ui.md", "api.md", "data.md", "flow.md"];
const docRank = (name: string): number => {
    const index = DOC_ORDER.indexOf(name);
    return index === -1 ? DOC_ORDER.length : index;
};

const main = (): void => {
    const options = parseArgs(process.argv.slice(2));

    const board = options.board ? (JSON.parse(read(options.board)) as Record<string, unknown>) : null;

    const moduleDocs = options.module
        ? readdirSync(options.module)
              .filter((name) => name.endsWith(".md"))
              .sort((a, b) => docRank(a) - docRank(b) || a.localeCompare(b))
              .map((name) => ({ name, owner: moduleDocOwner(name), text: read(join(options.module as string, name)) }))
        : [];
    if (options.module && moduleDocs.length === 0) {
        throw new Error(`no .md file in ${options.module}`);
    }

    // --doc files (an architecture record, a design note) render after the module docs, in flag order.
    const docs = [...moduleDocs, ...options.docs.map((path) => {
        if (!path.endsWith(".md")) throw new Error(`--doc needs a .md file: ${path}`);
        return { name: basename(path), owner: null, text: read(path) };
    })];

    const planText = options.plan ? read(options.plan) : null;
    const plan = options.plan && planText !== null
        ? { name: basename(options.plan), text: planText, graph: parsePlanGraph(planText) }
        : null;
    for (const warning of plan?.graph.warnings ?? []) console.warn(`render-board: plan graph: ${warning}`);

    const topic =
        (typeof board?.topic === "string" && board.topic) ||
        (options.module && basename(resolve(options.module))) ||
        (plan && plan.name.replace(/\.md$/, "")) ||
        "board";

    const data = {
        topic,
        generatedAt: new Date().toISOString(),
        sources: {
            board: options.board ?? null,
            module: options.module ?? null,
            docs: options.docs,
            plan: options.plan ?? null,
        },
        board,
        docs,
        plan,
    };

    const template = read(join(assets, "board.html"));
    const mermaidJs = read(join(assets, "vendor", "mermaid.min.js"));
    const markedJs = read(join(assets, "vendor", "marked.umd.js"));
    const purifyJs = read(join(assets, "vendor", "purify.min.js"));
    // JSON inside a <script> tag: escape "<" so "</script>" in a doc cannot close the tag.
    const payload = JSON.stringify(data).replace(/</g, "\\u003c");

    // Function replacers: the vendor code contains "$" sequences that String.replace would expand.
    const html = template
        .replace("/*__MARKED__*/", () => markedJs)
        .replace("/*__PURIFY__*/", () => purifyJs)
        .replace("/*__MERMAID__*/", () => mermaidJs)
        .replace("/*__DATA__*/null", () => payload);

    const safeTopic = topic.replace(/[^a-zA-Z0-9._-]+/g, "-");
    const boardDir = join(repoRoot, ".design-board");
    const out = resolve(options.out ?? join(boardDir, `${safeTopic}.html`));
    if (!out.startsWith(`${boardDir}/`)) {
        throw new Error(`--out must stay inside ${boardDir}`);
    }
    // The check above is lexical. Symlinks could still send the write outside the repo, so:
    // 1. .design-board itself must be a real directory;
    // 2. every ancestor between it and the target is checked with lstat before it is created;
    // 3. the file is opened with O_NOFOLLOW, which also rejects a dangling symlink target.
    if (!existsSync(boardDir)) mkdirSync(boardDir);
    if (lstatSync(boardDir).isSymbolicLink() || realpathSync(boardDir) !== boardDir) {
        throw new Error(`${boardDir} is a symlink; refusing to write through it`);
    }
    let dir = boardDir;
    for (const part of relative(boardDir, dirname(out)).split(sep).filter(Boolean)) {
        dir = join(dir, part);
        if (existsSync(dir)) {
            if (lstatSync(dir).isSymbolicLink()) throw new Error(`${dir} is a symlink; refusing to write through it`);
        } else {
            mkdirSync(dir);
        }
    }
    // 4. The HTML is written to a brand-new file (O_EXCL: the inode is ours, never an existing
    //    hard link to a file elsewhere), then renamed over the target. A rename replaces the
    //    directory entry and never truncates the old inode, so a hard link at the target
    //    cannot be used to overwrite another file.
    const { O_WRONLY, O_CREAT, O_EXCL, O_NOFOLLOW } = constants;
    const tmp = join(dirname(out), `.${basename(out)}.${process.pid}.${Date.now()}.tmp`);
    const fd = openSync(tmp, O_WRONLY | O_CREAT | O_EXCL | O_NOFOLLOW, 0o644);
    try {
        writeSync(fd, html);
    } finally {
        closeSync(fd);
    }
    if (existsSync(out) && lstatSync(out).isSymbolicLink()) {
        unlinkSync(tmp);
        throw new Error(`${out} is a symlink; refusing to replace it`);
    }
    renameSync(tmp, out);
    console.log(`board written: ${out}`);

    if (options.open) {
        const opener = process.platform === "darwin" ? "open" : "xdg-open";
        spawn(opener, [out], { stdio: "ignore", detached: true }).unref();
    }
};

try {
    main();
} catch (error) {
    console.error(`render-board: ${error instanceof Error ? error.message : String(error)}`);
    process.exit(1);
}
