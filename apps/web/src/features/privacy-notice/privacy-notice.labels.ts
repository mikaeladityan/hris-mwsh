import type { Schema } from "@/lib/contract-types";
import { PERMISSIONS, getAllPermissions } from "@/shared/permissions";

/** The keys that decide a step. A holder of one sees the tab "Menunggu Saya" and the decision buttons (ui.md). */
export const REVIEW_KEYS = [PERMISSIONS.privacyNotice.reviewSecurity, PERMISSIONS.privacyNotice.reviewLegal, PERMISSIONS.privacyNotice.approve];

const PERMISSION_LABELS = new Map(getAllPermissions().map((entry) => [entry.key, entry.description]));
/** The Indonesian name of the key that decides a step (the catalog description). */
export const permissionLabel = (key: string): string => PERMISSION_LABELS.get(key) ?? key;

export const NOTICE_STATUS_LABELS: Record<Schema<"PrivacyNoticeStatus">, string> = {
    DRAFT: "Draf",
    IN_REVIEW: "Dalam Peninjauan",
    PUBLISHED: "Dipublikasikan",
};

export const NOTICE_STATUS_STYLES: Record<Schema<"PrivacyNoticeStatus">, string> = {
    DRAFT: "border-border bg-muted text-muted-foreground",
    IN_REVIEW: "border-warning/25 bg-warning/10 text-warning",
    PUBLISHED: "border-success/25 bg-success/10 text-success",
};

export const NOTICE_STEP_STATUS_LABELS: Record<Schema<"PrivacyNoticeStepStatus">, string> = {
    WAITING: "Menunggu",
    APPROVED: "Disetujui",
    REJECTED: "Ditolak",
    SKIPPED: "Dilewati",
};

export const NOTICE_DECISION_LABELS: Record<Schema<"PrivacyNoticeDecisionKind">, string> = {
    APPROVED: "Disetujui",
    REJECTED: "Ditolak",
};

export const NOTICE_SCOPE_LABELS: Record<Schema<"PrivacyNoticeScope">, string> = {
    all: "Semua",
    waiting_me: "Menunggu Saya",
};

export const NOTICE_SCOPE_EMPTY: Record<Schema<"PrivacyNoticeScope">, string> = {
    all: "Belum ada versi pemberitahuan privasi.",
    waiting_me: "Tidak ada versi yang menunggu Anda.",
};

/** A draft that was never submitted has no number (BR1). */
export const DRAFT_NUMBER_LABEL = "Draf";

export const MATERIAL_LABELS = { true: "Material", false: "Minor" } as const;

/** The text of a refused action, by the 409 or 403 code of endpoints 4 to 8 (P-AC4, P-AC10). */
export const NOTICE_ACTION_ERRORS: Record<string, string> = {
    NOT_DRAFT: "Versi sudah bukan draf, jadi tidak bisa diubah. Muat ulang halaman.",
    ALREADY_SUBMITTED: "Versi sudah pernah diajukan, jadi tidak bisa dihapus.",
    STEP_NOT_CURRENT: "Langkah ini bukan langkah yang sedang berjalan. Muat ulang halaman.",
    SELF_APPROVAL: "Penulis versi tidak boleh memutuskan langkahnya sendiri.",
};

export const SUBMIT_NO_CATEGORY_MESSAGE = "Pilih minimal 1 kategori perubahan sebelum mengajukan.";
export const SUBMIT_UNSAVED_MESSAGE = "Simpan perubahan dulu sebelum mengajukan.";
export const BODY_LIMIT = 20_000;
