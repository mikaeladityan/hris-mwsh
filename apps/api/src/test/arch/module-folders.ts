// N1 folders (A01, BR14): find `shared/` and `internal/` folders under a modules root.
import { existsSync, readdirSync } from "node:fs";
import { join, posix } from "node:path";

export type FolderKind = "shared" | "internal";

export interface ModuleFolder {
    /** Folder path relative to the scan root, for example `item/shared`. */
    folder: string;
    kind: FolderKind;
}

/** Baseline entry of a `shared/` folder that a later task removes. */
export interface SharedBaselineEntry {
    folder: string;
    /** The plan task that removes the folder. */
    removedBy: string;
}

/** Baseline entry of an existing `internal/` folder. `doc` is the doc that records the folder, relative to the repository root. */
export interface InternalBaselineEntry {
    folder: string;
    doc: string;
}

export function findModuleFolders(root: string): ModuleFolder[] {
    const found: ModuleFolder[] = [];
    const walk = (dir: string, relative: string): void => {
        for (const entry of readdirSync(join(root, relative), { withFileTypes: true })) {
            if (!entry.isDirectory()) continue;
            const next = relative === "" ? entry.name : posix.join(relative, entry.name);
            if (entry.name === "shared" || entry.name === "internal") found.push({ folder: next, kind: entry.name });
            walk(dir, next);
        }
    };
    walk(root, "");
    return found.sort((a, b) => a.folder.localeCompare(b.folder));
}

export interface FolderCheck {
    violations: string[];
}

export function checkModuleFolders(
    folders: ModuleFolder[],
    sharedBaseline: SharedBaselineEntry[],
    internalBaseline: InternalBaselineEntry[],
): FolderCheck {
    const sharedListed = new Set(sharedBaseline.map((entry) => entry.folder));
    const internalListed = new Set(internalBaseline.map((entry) => entry.folder));
    const shared = folders.filter((f) => f.kind === "shared");
    const internal = folders.filter((f) => f.kind === "internal");
    const sharedFound = new Set(shared.map((f) => f.folder));
    const internalFound = new Set(internal.map((f) => f.folder));
    const violations: string[] = [];

    for (const f of shared) {
        if (!sharedListed.has(f.folder)) {
            violations.push(`[N1] shared/ folder is not allowed (move its files to the owner as .service.ts or .utils.ts): ${f.folder}`);
        }
    }
    for (const f of internal) {
        if (!internalListed.has(f.folder)) {
            violations.push(`[N1] new internal/ folder needs a baseline entry with a recorded decision doc: ${f.folder}`);
        }
    }
    for (const entry of sharedBaseline) {
        if (!sharedFound.has(entry.folder)) violations.push(`[N1] stale shared/ baseline entry (folder is gone; delete the entry): ${entry.folder}`);
    }
    for (const entry of internalBaseline) {
        if (!internalFound.has(entry.folder)) {
            violations.push(`[N1] stale internal/ baseline entry (folder is gone; delete the entry): ${entry.folder}`);
        } else if (entry.doc.trim() === "") {
            violations.push(`[N1] internal/ baseline entry names no decision doc: ${entry.folder}`);
        } else if (!existsSync(join("../..", entry.doc))) {
            violations.push(`[N1] internal/ baseline entry names a doc that does not exist (${entry.doc}): ${entry.folder}`);
        }
    }
    return { violations };
}
