#!/usr/bin/env bun
import { Project } from "ts-morph";
import { rules } from "./conventions/index.js";
import type { Violation } from "./conventions/index.js";

const parseSelected = (argv: string[]): Set<string> => {
    const selected = new Set<string>();
    for (let i = 0; i < argv.length; i++) {
        if (argv[i] === "--rule" && argv[i + 1]) {
            selected.add(argv[++i]!);
        }
    }
    return selected;
};

const main = (): void => {
    const selected = parseSelected(process.argv.slice(2));
    const active = selected.size === 0 ? rules : rules.filter((r) => selected.has(r.id));

    if (selected.size > 0 && active.length === 0) {
        console.error(`No rules matched: ${[...selected].join(", ")}`);
        process.exit(2);
    }

    const project = new Project({ tsConfigFilePath: "tsconfig.json" });
    project.addSourceFilesAtPaths("src/**/*.{ts,tsx}");

    const all: Violation[] = active.flatMap((r) => r.check(project));
    all.sort((a, b) => a.file.localeCompare(b.file) || a.line - b.line);

    for (const v of all) {
        console.log(`${v.file}:${v.line}: [${v.rule}] ${v.message} (${v.severity})`);
    }

    const errorCount = all.filter((v) => v.severity === "error").length;
    const warnCount = all.filter((v) => v.severity === "warn").length;
    console.log(`\n${errorCount} error, ${warnCount} warn`);
    process.exit(errorCount > 0 ? 1 : 0);
};

main();
