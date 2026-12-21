import { test, expect } from "vitest";
import { Project } from "ts-morph";
import { createF002, f002 } from "../../../scripts/conventions/f002-mutation-hook-naming.js";
import { F002_BASELINE } from "../../../scripts/conventions/f002-baseline.js";
import { rules } from "../../../scripts/conventions/index.js";

const HOOK_PATH = "/repo/apps/web/src/features/qc/issue/use.issue.ts";

const hooks = (code: string, path = HOOK_PATH): Project => {
    const p = new Project({ useInMemoryFileSystem: true });
    p.createSourceFile(path, code);
    return p;
};

const WRAPPED = `
import { useQCMutation } from "../incoming/qc-mutation";
export const useIssueCreate = () => useQCMutation({ mutationFn: async () => 1 });
`;

test("F002: flags a hook that wraps useQCMutation under a name that is not useForm* or useAction*", () => {
    const v = createF002(new Set()).check(hooks(WRAPPED));
    expect(v).toHaveLength(1);
    expect(v[0]!.rule).toBe("F002");
    expect(v[0]!.severity).toBe("error");
    expect(v[0]!.message).toContain("useIssueCreate");
});

test("F002: passes a wrapper hook named useForm* or useAction*", () => {
    const v = createF002(new Set()).check(
        hooks(`export const useFormIssue = () => useQCMutation({});
               export const useActionIssue = () => useCustomMutation({});`),
    );
    expect(v).toEqual([]);
});

test("F002: flags a hook that mixes useQuery with a mutation wrapper", () => {
    const v = createF002(new Set()).check(
        hooks(`export const useFormMixed = () => { const q = useQuery({}); const m = useQCMutation({}); return { q, m }; };`),
    );
    expect(v).toHaveLength(1);
    expect(v[0]!.message).toContain("useQuery");
});

test("F002: a baseline entry silences its hook", () => {
    const v = createF002(new Set(["src/features/qc/issue/use.issue.ts#useIssueCreate"])).check(hooks(WRAPPED));
    expect(v).toEqual([]);
});

test("F002: a stale baseline entry fails when the hook now has a valid name", () => {
    const v = createF002(new Set(["src/features/qc/issue/use.issue.ts#useIssueCreate"])).check(
        hooks(`export const useFormIssue = () => useQCMutation({});`),
    );
    expect(v).toHaveLength(1);
    expect(v[0]!.message).toContain("Stale");
});

test("F002: a stale baseline entry fails when the hook no longer exists", () => {
    const v = createF002(new Set(["src/features/qc/issue/use.issue.ts#useGone"])).check(
        hooks(`export const useFormIssue = () => useQCMutation({});`),
    );
    expect(v).toHaveLength(1);
    expect(v[0]!.message).toContain("Stale");
});

test("F002: the real baseline is empty (HRIS has no legacy hook names), and the rule is registered", () => {
    expect(F002_BASELINE.size).toBe(0);
    expect(rules).toContain(f002);
});

test("F002: flags an exported hook that reaches a mutation wrapper through a local helper hook", () => {
    const v = createF002(new Set()).check(
        hooks(`function useInner() { return useQCMutation({}); }
               export function useIssueCreate() { return useInner(); }`),
    );
    expect(v).toHaveLength(1);
    expect(v[0]!.message).toContain("useIssueCreate");
});

test("F002: follows two levels of local helpers and survives a recursive helper", () => {
    const v = createF002(new Set()).check(
        hooks(`const useLeaf = () => useQCMutation({});
               const useMid = () => useLeaf();
               function useLoop(): unknown { return useLoop(); }
               export const useIssueCreate = () => { useLoop(); return useMid(); };
               export const useFormOk = () => useMid();`),
    );
    expect(v).toHaveLength(1);
    expect(v[0]!.message).toContain("useIssueCreate");
});

test("F002: leaves a call to an unresolvable hook unchecked", () => {
    const v = createF002(new Set()).check(
        hooks(`import { useElsewhere } from "./elsewhere";
               export const useIssueCreate = () => useElsewhere();`),
    );
    expect(v).toEqual([]);
});

test("F002: a helper hook that mixes useQuery with a wrapper through a helper is flagged by the mixing check", () => {
    const v = createF002(new Set()).check(
        hooks(`const useInner = () => useQCMutation({});
               export const useFormMixed = () => { useQuery({}); return useInner(); };`),
    );
    expect(v).toHaveLength(1);
    expect(v[0]!.message).toContain("useQuery");
});

const DIRECT_PATH = "/repo/apps/web/src/features/thing/use.thing.ts";

test("F002: flags a direct useMutation hook named useSaveThing (FD10)", () => {
    const v = createF002(new Set()).check(
        hooks(`export const useSaveThing = () => useMutation({ mutationFn: async () => 1 });`, DIRECT_PATH),
    );
    expect(v).toHaveLength(1);
    expect(v[0]!.rule).toBe("F002");
    expect(v[0]!.message).toContain("useSaveThing");
});

test("F002: passes a direct useMutation hook named useFormThing or useActionThing", () => {
    const v = createF002(new Set()).check(
        hooks(
            `export const useFormThing = () => useMutation({ mutationFn: async () => 1 });
             export function useActionThing() { const m = useMutation({ mutationFn: async () => 1 }); return m; }`,
            DIRECT_PATH,
        ),
    );
    expect(v).toEqual([]);
});

test("F002: flags a direct useMutation reached through a local helper hook", () => {
    const v = createF002(new Set()).check(
        hooks(
            `const useInner = () => useMutation({ mutationFn: async () => 1 });
             export const useSaveThing = () => useInner();`,
            DIRECT_PATH,
        ),
    );
    expect(v).toHaveLength(1);
});

test("F002: a baseline entry silences a direct hook; renaming it makes the entry stale", () => {
    const entry = new Set(["src/features/thing/use.thing.ts#useSaveThing"]);
    const code = `export const useSaveThing = () => useMutation({ mutationFn: async () => 1 });`;
    expect(createF002(entry).check(hooks(code, DIRECT_PATH))).toEqual([]);
    const renamed = createF002(entry).check(
        hooks(code.replace("useSaveThing", "useFormThing"), DIRECT_PATH),
    );
    expect(renamed).toHaveLength(1);
    expect(renamed[0]!.message).toContain("Stale");
});
