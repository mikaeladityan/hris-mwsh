import type { AuthUser } from "@/features/auth/auth.schema";
import type { ResponseSettingsChangeDTO, ResponseSettingsChangeDetailDTO } from "@/lib/contract-types";

export const MAKER_ID = "1a2b3c4d-5e6f-4a7b-8c9d-0e1f2a3b4c5d";
export const CHECKER_ID = "2b3c4d5e-6f70-4b8c-9d0e-1f2a3b4c5d6e";
export const CHANGE_ID = "3c4d5e6f-7081-4c9d-8e1f-2a3b4c5d6e7f";

export const change = (patch: Partial<ResponseSettingsChangeDTO> = {}): ResponseSettingsChangeDTO => ({
    id: CHANGE_ID,
    target_type: "parameter",
    target_key: "test.rate",
    target_name: "Tarif uji",
    action: "create",
    status: "pending",
    scope: { level: "company", id: "5f1d6a8e-1a2b-4c3d-8e4f-5a6b7c8d9e0f", name: "Perusahaan A", company_name: null },
    effective_from: "2027-03-01",
    maker: { id: MAKER_ID, name: "Maker Satu" },
    submitted_at: "2026-12-22T01:00:00.000Z",
    decided_at: null,
    current_step: 1,
    step_count: 2,
    step_due_at: "2026-12-23T01:00:00.000Z",
    ...patch,
});

export const changeDetail = (patch: Partial<ResponseSettingsChangeDetailDTO> = {}): ResponseSettingsChangeDetailDTO => ({
    ...change(),
    reason: "Menyesuaikan tarif",
    old_value: 5,
    new_value: 8,
    impact: {
        account_count: 12,
        affected_versions: [
            { version_id: "0e8f1c3a-7b2d-4c5e-9f10-2a3b4c5d6e7f", effective_from: "2026-01-01", effective_to: null, value: 5, change: "ended" },
        ],
    },
    steps: [
        {
            order: 1,
            approver_permission: "settings:approve",
            escalation_permission: "settings:manage",
            condition: null,
            time_limit_hours: 24,
            status: "waiting",
            decided_by: null,
            decided_at: null,
            due_at: "2026-12-23T01:00:00.000Z",
            note: null,
        },
        {
            order: 2,
            approver_permission: "settings:approve",
            escalation_permission: "settings:manage",
            condition: null,
            time_limit_hours: 24,
            status: "waiting",
            decided_by: null,
            decided_at: null,
            due_at: null,
            note: null,
        },
    ],
    can_decide: true,
    ...patch,
});

export const userWith = (permissions: string[], id = CHECKER_ID): AuthUser => ({
    id,
    email: "a@b.com",
    status: "ACTIVE",
    role: "STAFF",
    permissions,
    profile: { first_name: "Mika", last_name: null, photo: null },
});
