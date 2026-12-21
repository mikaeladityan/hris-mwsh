import { Project } from "ts-morph";

/** In-memory project from a map of `path → source` (slice 1 fixture pattern). */
export const project = (files: Record<string, string>): Project => {
    const p = new Project({ useInMemoryFileSystem: true });
    for (const [path, code] of Object.entries(files)) p.createSourceFile(path, code);
    return p;
};
