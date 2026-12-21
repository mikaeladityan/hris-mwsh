// A06 (BR34): `new PrismaClient` only in src/config/prisma.ts (two clients: prisma and advisoryLockPrisma).
export interface ScannedFile {
    /** Path relative to `apps/api`. */
    path: string;
    content: string;
}

export const CONFIG_FILE = "src/config/prisma.ts";
export const ALLOWED_CLIENTS = 2;

const CREATION = /\bnew\s+(?:\w+\.)?PrismaClient\b/g;

// Comments and string literals do not create a client. Template text is dropped, but each `${...}` expression is code and stays.
const stripNonCode = (source: string): string => {
    let out = "";
    let i = 0;
    // Each open template interpolation records the brace depth at which it closes.
    const braces: number[] = [];
    let depth = 0;
    const skipTemplateText = () => {
        // Called after an opening backtick or after the `}` of an interpolation. Stops after the closing backtick or at `${`.
        while (i < source.length) {
            const ch = source[i]!;
            if (ch === "\\") i += 2;
            else if (ch === "`") { i++; return; }
            else if (ch === "$" && source[i + 1] === "{") { i += 2; braces.push(depth); depth++; out += " "; return; }
            else i++;
        }
    };
    while (i < source.length) {
        const ch = source[i]!;
        const next = source[i + 1];
        if (ch === "/" && next === "*") {
            const end = source.indexOf("*/", i + 2);
            i = end === -1 ? source.length : end + 2;
        } else if (ch === "/" && next === "/") {
            const end = source.indexOf("\n", i);
            i = end === -1 ? source.length : end;
        } else if (ch === '"' || ch === "'") {
            i++;
            while (i < source.length && source[i] !== ch && source[i] !== "\n") i += source[i] === "\\" ? 2 : 1;
            i++;
            out += '""';
        } else if (ch === "`") {
            i++;
            out += '""';
            skipTemplateText();
        } else if (ch === "{") {
            depth++; out += ch; i++;
        } else if (ch === "}") {
            depth--; i++;
            if (braces.length > 0 && braces[braces.length - 1] === depth) { braces.pop(); out += " "; skipTemplateText(); }
            else out += ch;
        } else {
            out += ch; i++;
        }
    }
    return out;
};

export const countClientCreations = (source: string): number => [...stripNonCode(source).matchAll(CREATION)].length;

const isTestFile = (path: string): boolean => path.startsWith("src/test/") || /\.(test|spec)\.[cm]?[jt]sx?$/.test(path);

export function checkPrismaClientCreation(files: ScannedFile[]): { violations: string[] } {
    const violations: string[] = [];
    for (const file of files) {
        if (isTestFile(file.path)) continue;
        const count = countClientCreations(file.content);
        if (file.path === CONFIG_FILE) {
            if (count !== ALLOWED_CLIENTS) {
                violations.push(`[A06] ${CONFIG_FILE} creates ${count} PrismaClient instances; the rule allows ${ALLOWED_CLIENTS} (prisma and advisoryLockPrisma)`);
            }
        } else if (count > 0) {
            violations.push(`[A06] new PrismaClient outside ${CONFIG_FILE}: ${file.path}`);
        }
    }
    return { violations };
}

/** Every non-test source file under `src/`. `src/test/` (with its fixtures) is not scanned. */
export async function scanPrismaClientFiles(): Promise<ScannedFile[]> {
    const files: ScannedFile[] = [];
    for await (const path of new Bun.Glob("src/**/*.{ts,tsx,mts,cts,js}").scan(".")) {
        if (isTestFile(path)) continue;
        files.push({ path, content: await Bun.file(path).text() });
    }
    return files;
}
