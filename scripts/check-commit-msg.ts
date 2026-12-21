#!/usr/bin/env bun
// Validate commit subjects against Conventional Commits.
// The repo installs no Git hooks (docs/ai-development-flow.md §8.2). branch-finish runs:
//   bun scripts/check-commit-msg.ts --range origin/main..HEAD
//   <type>(<scope>)?!?: <subject>
// The type list matches docs/ai-development-flow.md §7.

const TYPES = [
    "feat",
    "fix",
    "docs",
    "style",
    "refactor",
    "perf",
    "test",
    "build",
    "ci",
    "chore",
    "revert",
] as const;

const PATTERN = new RegExp(`^(${TYPES.join("|")})(\\([a-z0-9.\\-_/]+\\))?!?: .+`);

/** Returns an error for a bad subject, or null when the subject passes or is skipped. */
export function checkSubject(subject: string): string | null {
    // Skip auto-generated merge/revert messages.
    if (/^(Merge|Revert|fixup!|squash!)\b/.test(subject)) return null;
    if (!PATTERN.test(subject)) return `not Conventional Commits: "${subject}"`;
    return null;
}

if (import.meta.main) {
    const i = process.argv.indexOf("--range");
    const range = i === -1 ? undefined : process.argv[i + 1];
    if (!range) {
        console.error("Usage: bun scripts/check-commit-msg.ts --range <base>..<head>");
        process.exit(1);
    }
    const log = Bun.spawnSync(["git", "log", "--format=%s", range], { stdout: "pipe", stderr: "pipe" });
    if (log.exitCode !== 0) {
        console.error(`git log failed: ${log.stderr.toString().trim()}`);
        process.exit(1);
    }
    const subjects = log.stdout.toString().split("\n").filter((line) => line.trim().length > 0);
    const errors = subjects.map(checkSubject).filter((e): e is string => e !== null);
    for (const subject of subjects) {
        if (subject.length > 72) console.warn(`⚠ subject ${subject.length} chars (>72): "${subject}"`);
    }
    if (errors.length) {
        for (const error of errors) console.error(`✗ ${error}`);
        console.error(`Format: <type>(<scope>): <subject>; type: ${TYPES.join(" | ")}`);
        process.exit(1);
    }
    console.log(`commit-msg: ${subjects.length} subject(s) ok`);
}
