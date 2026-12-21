import { afterAll, describe, expect, test } from "bun:test";
import prisma from "../../config/prisma.js";
import { ConflictError, ForbiddenError, NotFoundError } from "../../lib/errors.js";
import {
    changeVisibilitiesDivision,
    createDivision,
    getDivision,
    getDivisionTree,
    hardDeleteDivision,
    listDivisions,
    updateDivision,
} from "../../modules/application/rbac/division/division.service.js";
import { cleanupRbacFixtures, createAccountFixture, createRoleFixture } from "../fixtures/rbac.js";

const PREFIX = `dsvc-${Date.now()}`;
const n = (label: string) => `${PREFIX} ${label}`;
const MISSING = "11111111-1111-4111-8111-111111111111";

afterAll(() => cleanupRbacFixtures(PREFIX));

describe("createDivision", () => {
    test("creates a root Division with a slug from the name", async () => {
        const div = await createDivision({ name: n("Finance") });
        expect(div).toMatchObject({ name: n("Finance"), slug: `${PREFIX}-finance`, parent_id: null, deleted_at: null });
    });

    test("creates a sub-division under a visible parent", async () => {
        const parent = await createDivision({ name: n("Ops") });
        const child = await createDivision({ name: n("Ops Unit"), parent_id: parent.id });
        expect(child.parent_id).toBe(parent.id);
    });

    test("404 for a missing or hidden parent", async () => {
        await expect(createDivision({ name: n("Orphan"), parent_id: MISSING })).rejects.toThrow(NotFoundError);
        const hidden = await createDivision({ name: n("Hidden Parent") });
        await changeVisibilitiesDivision(hidden.id, "hide");
        await expect(createDivision({ name: n("Under Hidden"), parent_id: hidden.id })).rejects.toThrow(NotFoundError);
    });

    test("409 for a sibling name clash (case-insensitive, hidden siblings count)", async () => {
        const parent = await createDivision({ name: n("Sib Parent") });
        await createDivision({ name: n("QC"), parent_id: parent.id });
        await expect(createDivision({ name: n("qc").toUpperCase(), parent_id: parent.id })).rejects.toThrow(ConflictError);
        const hidden = await createDivision({ name: n("Hidden Sib"), parent_id: parent.id });
        await changeVisibilitiesDivision(hidden.id, "hide");
        await expect(createDivision({ name: n("Hidden Sib"), parent_id: parent.id })).rejects.toThrow(ConflictError);
    });

    test("the same name under another parent is allowed and gets a -2 slug", async () => {
        const a = await createDivision({ name: n("Branch A") });
        const b = await createDivision({ name: n("Branch B") });
        const first = await createDivision({ name: n("Gudang"), parent_id: a.id });
        const second = await createDivision({ name: n("Gudang"), parent_id: b.id });
        expect(first.slug).toBe(`${PREFIX}-gudang`);
        expect(second.slug).toBe(`${PREFIX}-gudang-2`);
    });
});

describe("listDivisions and getDivision", () => {
    test("filters by parent_id and hides hidden Divisions", async () => {
        const parent = await createDivision({ name: n("List Parent") });
        const visible = await createDivision({ name: n("List Visible"), parent_id: parent.id });
        const hidden = await createDivision({ name: n("List Hidden"), parent_id: parent.id });
        await changeVisibilitiesDivision(hidden.id, "hide");
        const result = await listDivisions({ parent_id: parent.id, page: 1, take: 50 }, { perms: [], is_system: true });
        expect(result.items.map((d) => d.id)).toEqual([visible.id]);
        expect(result.total).toBe(1);
        await expect(getDivision(hidden.id)).rejects.toThrow(NotFoundError);
        expect((await getDivision(visible.id)).parent_id).toBe(parent.id);
    });
});

describe("listDivisions visibility (#114)", () => {
    const manager = { perms: ["system:division:manage"], is_system: false };
    const reader = { perms: ["system:account:assign"], is_system: false };
    const system = { perms: [], is_system: true };

    test("hidden lists only hidden Divisions and all lists both", async () => {
        const parent = await createDivision({ name: n("Vis Parent") });
        const visible = await createDivision({ name: n("Vis Visible"), parent_id: parent.id });
        const hidden = await createDivision({ name: n("Vis Hidden"), parent_id: parent.id });
        await changeVisibilitiesDivision(hidden.id, "hide");

        const onlyHidden = await listDivisions({ parent_id: parent.id, visibility: "hidden" }, manager);
        const both = await listDivisions({ parent_id: parent.id, visibility: "all" }, manager);
        const active = await listDivisions({ parent_id: parent.id }, reader);

        expect(onlyHidden.items.map((d) => d.id)).toEqual([hidden.id]);
        expect(onlyHidden.items[0]?.deleted_at).toBeInstanceOf(Date);
        expect(both.items.map((d) => d.id).sort()).toEqual([hidden.id, visible.id].sort());
        expect(both.total).toBe(2);
        expect(active.items.map((d) => d.id)).toEqual([visible.id]);
    });

    test("hidden and all need system:division:manage; is_system bypasses", async () => {
        await expect(listDivisions({ visibility: "hidden" }, reader)).rejects.toThrow(ForbiddenError);
        await expect(listDivisions({ visibility: "all" }, reader)).rejects.toThrow(ForbiddenError);
        expect((await listDivisions({ visibility: "hidden" }, system)).total).toBeGreaterThanOrEqual(0);
        expect((await listDivisions({ visibility: "all" }, system)).total).toBeGreaterThanOrEqual(0);
        expect((await listDivisions({ visibility: "active" }, reader)).total).toBeGreaterThanOrEqual(0);
    });
});

describe("updateDivision", () => {
    test("moves a Division under a new parent and back to the root", async () => {
        const a = await createDivision({ name: n("Move A") });
        const b = await createDivision({ name: n("Move B") });
        expect((await updateDivision(b.id, { parent_id: a.id })).parent_id).toBe(a.id);
        expect((await updateDivision(b.id, { parent_id: null })).parent_id).toBeNull();
    });

    test("409 DIVISION_CYCLE for the Division itself and for a descendant", async () => {
        const a = await createDivision({ name: n("Cycle A") });
        const b = await createDivision({ name: n("Cycle B"), parent_id: a.id });
        const c = await createDivision({ name: n("Cycle C"), parent_id: b.id });
        await expect(updateDivision(a.id, { parent_id: a.id })).rejects.toMatchObject({ statusCode: 409, code: "DIVISION_CYCLE" });
        await expect(updateDivision(a.id, { parent_id: c.id })).rejects.toMatchObject({ statusCode: 409, code: "DIVISION_CYCLE" });
        expect((await prisma.division.findUniqueOrThrow({ where: { id: a.id } })).parent_id).toBeNull();
    });

    test("404 for a hidden or missing new parent", async () => {
        const div = await createDivision({ name: n("Move Hidden") });
        const hidden = await createDivision({ name: n("Hidden Target") });
        await changeVisibilitiesDivision(hidden.id, "hide");
        await expect(updateDivision(div.id, { parent_id: hidden.id })).rejects.toThrow(NotFoundError);
        await expect(updateDivision(div.id, { parent_id: MISSING })).rejects.toThrow(NotFoundError);
    });

    test("409 when the System Division moves", async () => {
        const system = await prisma.division.findUniqueOrThrow({ where: { slug: "system" } });
        const target = await createDivision({ name: n("System Target") });
        await expect(updateDivision(system.id, { parent_id: target.id })).rejects.toThrow(ConflictError);
        expect((await prisma.division.findUniqueOrThrow({ where: { id: system.id } })).parent_id).toBeNull();
    });

    test("409 for a sibling name clash in the new parent", async () => {
        const p = await createDivision({ name: n("Clash Parent") });
        await createDivision({ name: n("Clash"), parent_id: p.id });
        const other = await createDivision({ name: n("Clash") });
        await expect(updateDivision(other.id, { parent_id: p.id })).rejects.toThrow(ConflictError);
    });
});

describe("changeVisibilitiesDivision", () => {
    test("409 when a hide meets an active sub-division or an Account", async () => {
        const parent = await createDivision({ name: n("Hide Parent") });
        await createDivision({ name: n("Hide Child"), parent_id: parent.id });
        await expect(changeVisibilitiesDivision(parent.id, "hide")).rejects.toThrow(/sub-divisi/);

        const withAccount = await createDivision({ name: n("Hide Account") });
        const role = await createRoleFixture(PREFIX, "hideacc", { divisionId: withAccount.id });
        await createAccountFixture(PREFIX, "hideacc", role.roleId);
        await expect(changeVisibilitiesDivision(withAccount.id, "hide")).rejects.toThrow(/akun/);
    });

    test("409 when a show meets a hidden parent; hide then show works", async () => {
        const parent = await createDivision({ name: n("Show Parent") });
        const child = await createDivision({ name: n("Show Child"), parent_id: parent.id });
        await changeVisibilitiesDivision(child.id, "hide");
        await changeVisibilitiesDivision(parent.id, "hide");
        await expect(changeVisibilitiesDivision(child.id, "show")).rejects.toThrow(ConflictError);
        await changeVisibilitiesDivision(parent.id, "show");
        expect((await changeVisibilitiesDivision(child.id, "show")).deleted_at).toBeNull();
    });
});

describe("hardDeleteDivision", () => {
    test("409 with a sub-division (also hidden) or a Role; 409 for System", async () => {
        const parent = await createDivision({ name: n("Del Parent") });
        const child = await createDivision({ name: n("Del Child"), parent_id: parent.id });
        await changeVisibilitiesDivision(child.id, "hide");
        await expect(hardDeleteDivision(parent.id)).rejects.toThrow(ConflictError);

        const withRole = await createDivision({ name: n("Del Role") });
        await createRoleFixture(PREFIX, "delrole", { divisionId: withRole.id });
        await expect(hardDeleteDivision(withRole.id)).rejects.toThrow(ConflictError);

        const system = await prisma.division.findUniqueOrThrow({ where: { slug: "system" } });
        await expect(hardDeleteDivision(system.id)).rejects.toThrow(ConflictError);
    });

    test("deletes an empty Division", async () => {
        const div = await createDivision({ name: n("Del Empty") });
        await hardDeleteDivision(div.id);
        expect(await prisma.division.findUnique({ where: { id: div.id } })).toBeNull();
    });
});

describe("getDivisionTree", () => {
    test("nests active Divisions with their Roles and account counts", async () => {
        const root = await createDivision({ name: n("Tree Root") });
        const unit = await createDivision({ name: n("Tree Unit"), parent_id: root.id });
        const hidden = await createDivision({ name: n("Tree Hidden"), parent_id: unit.id });
        await changeVisibilitiesDivision(hidden.id, "hide");
        const role = await createRoleFixture(PREFIX, "tree", { divisionId: unit.id, permissions: ["activity_log:read"] });
        await createAccountFixture(PREFIX, "tree-a", role.roleId);
        await createAccountFixture(PREFIX, "tree-b", role.roleId);

        const tree = await getDivisionTree();
        const rootNode = tree.find((node) => node.id === root.id);
        expect(rootNode?.parent_id).toBeNull();
        const unitNode = rootNode?.children.find((node) => node.id === unit.id);
        expect(unitNode?.children).toEqual([]);
        expect(unitNode?.roles).toEqual([
            {
                id: role.roleId,
                slug: `${PREFIX}-tree`,
                name: `${n("Tree Unit")} · ${PREFIX} tree Posisi`,
                position: expect.objectContaining({ id: role.positionId, is_system: false }),
                account_count: 2,
            },
        ]);
        expect(tree.some((node) => node.id === hidden.id)).toBe(false);
    });
});
