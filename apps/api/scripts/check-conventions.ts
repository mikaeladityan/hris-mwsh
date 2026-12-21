#!/usr/bin/env bun
import { Project } from "ts-morph";
import { rules } from "./conventions/index.js";
import type { Violation } from "./conventions/index.js";

// Parse `--rule R002 --rule R004`; no flag => run all rules. Accepts both the
// short ID (`R003`) and the descriptive form the backend-* skills use
// (`R003-mutation-needs-transaction`) by normalizing to the leading `R<n>`.
const normalizeRuleId = (raw: string): string => raw.match(/^R\d+/)?.[0] ?? raw;

const parseSelected = (argv: string[]): Set<string> => {
    const selected = new Set<string>();
    for (let i = 0; i < argv.length; i++) {
        if (argv[i] === "--rule" && argv[i + 1]) {
            selected.add(normalizeRuleId(argv[++i]!));
        }
    }
    return selected;
};

const main = (): void => {
    const selected = parseSelected(process.argv.slice(2));
    const active =
        selected.size === 0 ? rules : rules.filter((r) => selected.has(r.id));

    if (active.length === 0) {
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

    const errors = all.filter((v) => v.severity === "error");
    console.log(`\n${errors.length} error, ${all.length - errors.length} warn`);
    process.exit(errors.length > 0 ? 1 : 0);
};

main();
