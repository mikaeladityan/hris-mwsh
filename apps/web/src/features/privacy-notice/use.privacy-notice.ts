import { useCallback, useMemo } from "react";
import { skipToken, useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { useNavigate, useSearch } from "@tanstack/react-router";
import { useSetAtom } from "jotai";
import { useDebouncedUrlInput } from "@/shared/hooks";
import type { QueryPrivacyNoticeVersionDTO } from "@hris/shared/privacy-notice/version.schema";
import { usePermissions } from "@/features/auth/use.permissions";
import { useCommandAttemptSlot } from "@/hooks/use-command-attempt-slot";
import { useSessionCommand, type SessionCommandIdentity, type SessionCommandSlot } from "@/hooks/use-session-command";
import { apiErrorCode, type ApiClientError } from "@/lib/api-error";
import type {
    QueryPrivacyNoticeVersionListDTO,
    RequestMePrivacyNoticeAcknowledgementDTO,
    RequestPrivacyNoticeRejectDTO,
    RequestPrivacyNoticeVersionCreateDTO,
    RequestPrivacyNoticeVersionUpdateDTO,
    ResponseMePrivacyNoticeAcknowledgementDTO,
    ResponsePrivacyNoticeVersionDTO,
} from "@/lib/contract-types";
import { PERMISSIONS } from "@/shared/permissions";
import { errorAtom, notificationAtom } from "@/shared/store";
import { PRIVACY_NOTICE_KEY, privacyNoticeQueries } from "./privacy-notice.queries";
import * as privacyNoticeService from "./privacy-notice.service";

// ── READ ──────────────────────────────────────────────────────────────────────
// A read of the HR screens waits for `privacy-notice:read` (L073). The API `RequirePerm` stays the authority.
function useCanRead(): boolean {
    return usePermissions().has(PERMISSIONS.privacyNotice.read);
}

/** Page size of the version list (`privacy-notice/ui.md` → List loading mode). */
export const PRIVACY_NOTICE_LIST_TAKE = 20;

export function usePrivacyNoticeList(params: QueryPrivacyNoticeVersionListDTO) {
    const options = privacyNoticeQueries.list(params);
    return useQuery({ ...options, queryFn: useCanRead() ? options.queryFn : skipToken });
}

/** The version with its steps and history (full, no paging). */
export function usePrivacyNoticeVersion(id: string) {
    const options = privacyNoticeQueries.detail(id);
    return useQuery({ ...options, queryFn: useCanRead() && id.length > 0 ? options.queryFn : skipToken });
}

/** The status of the signed-in employee. It is self-service: no permission key gates it (api.md endpoint 9). */
export function useMePrivacyNotice() {
    return useQuery(privacyNoticeQueries.mine());
}

// ── TableState — URL state of `/privacy-notice` via TanStack Router (FD04) ────
const LIST_ROUTE_ID = "/(application)/privacy-notice/";
const LIST_ROUTE_PATH = "/privacy-notice/";

/**
 * Search, status, company, tab, and page live in the URL. Without `scope`, the first tab is "Semua". A filter or tab
 * change resets `page`.
 */
export function usePrivacyNoticeTableState() {
    const navigate = useNavigate({ from: LIST_ROUTE_PATH });
    const search = useSearch({ from: LIST_ROUTE_ID });
    const patch = useCallback(
        (next: Partial<QueryPrivacyNoticeVersionDTO>) =>
            navigate({ from: LIST_ROUTE_PATH, search: (prev: QueryPrivacyNoticeVersionDTO) => ({ ...prev, ...next }) }),
        [navigate],
    );
    const commitSearch = useCallback((value: string) => void patch({ search: value || undefined, page: 1 }), [patch]);
    const { value: searchInput, setValue: setSearchInput } = useDebouncedUrlInput(search.search ?? "", commitSearch);
    const scope = search.scope ?? "all";
    const queryParams = useMemo<QueryPrivacyNoticeVersionListDTO>(
        () => ({
            scope,
            search: search.search,
            status: search.status,
            company_id: search.company_id,
            page: search.page ?? 1,
            take: search.take ?? PRIVACY_NOTICE_LIST_TAKE,
        }),
        [scope, search],
    );
    return {
        scope,
        search: searchInput,
        setSearch: setSearchInput,
        queryParams,
        page: queryParams.page ?? 1,
        take: queryParams.take ?? PRIVACY_NOTICE_LIST_TAKE,
        setScope: (next: NonNullable<QueryPrivacyNoticeVersionDTO["scope"]>) => patch({ scope: next, page: 1 }),
        setStatus: (status?: QueryPrivacyNoticeVersionDTO["status"]) => patch({ status, page: 1 }),
        setCompany: (company_id?: string) => patch({ company_id, page: 1 }),
        setPage: (page: number) => patch({ page }),
    };
}

// ── WRITE ─────────────────────────────────────────────────────────────────────
/** Create and update a draft. Field errors are mapped by the form (`handleApiFormError`). */
export function useFormPrivacyNotice() {
    const setNotif = useSetAtom(notificationAtom);
    const qc = useQueryClient();
    const refresh = () => void qc.invalidateQueries({ queryKey: [...PRIVACY_NOTICE_KEY], type: "all" });

    const create = useMutation<ResponsePrivacyNoticeVersionDTO, ApiClientError, RequestPrivacyNoticeVersionCreateDTO>({
        mutationFn: (body) => privacyNoticeService.create(body),
        onSuccess: () => {
            setNotif({ title: "Buat Versi", message: "Draf versi berhasil dibuat" });
            refresh();
        },
    });
    const update = useMutation<ResponsePrivacyNoticeVersionDTO, ApiClientError, { id: string; body: RequestPrivacyNoticeVersionUpdateDTO }>({
        mutationFn: ({ id, body }) => privacyNoticeService.update(id, body),
        onSuccess: () => {
            setNotif({ title: "Ubah Versi", message: "Draf versi berhasil diperbarui" });
            refresh();
        },
    });
    return { create, update };
}

/** The submit command is only the version: the body of endpoint 6 has no other field than the key. */
export type PrivacyNoticeSubmitCommand = { id: string };
export type PrivacyNoticeSubmitSlot<TTarget> = SessionCommandSlot<PrivacyNoticeSubmitCommand, TTarget>;

/** The slot of the submit action. Call it in the component that stays mounted while the action shows (FS12). */
export const usePrivacyNoticeSubmitSlot = <TTarget>(): PrivacyNoticeSubmitSlot<TTarget> =>
    useCommandAttemptSlot<PrivacyNoticeSubmitCommand, SessionCommandIdentity, TTarget>();

// The key met another body (api.md endpoint 6). No resend code: no 4xx of this route is proven to come after its replay check.
const SUBMIT_RELEASE_CODES = ["IDEMPOTENCY_KEY_REUSED"] as const;

/**
 * Submit a draft with the shared session command: one `idempotency_key` per payload (FS10, FS12, P-AC34). A lost answer
 * becomes `uncertain`, and `resend` sends the same payload with the same key (DS-M07).
 */
export function useFormPrivacyNoticeSubmit<TTarget>(slot: PrivacyNoticeSubmitSlot<TTarget>, target: TTarget) {
    return useSessionCommand<PrivacyNoticeSubmitCommand, ResponsePrivacyNoticeVersionDTO, TTarget>({
        slot,
        target,
        execute: (command, idempotency_key) => privacyNoticeService.submit(command.id, { idempotency_key }),
        postReplayCodes: [],
        releaseCodes: SUBMIT_RELEASE_CODES,
        dependents: [PRIVACY_NOTICE_KEY],
        successToast: () => ({ title: "Ajukan Versi", message: "Versi diajukan untuk ditinjau" }),
    });
}

// ── ACTION ────────────────────────────────────────────────────────────────────
/**
 * Delete a draft, approve a step, reject a step. The privacy notice root is invalidated after every answer, also a failed
 * one: a 409 `STEP_NOT_CURRENT` means the version moved on, so the screen must read the new state.
 */
export function useActionPrivacyNotice() {
    const setNotif = useSetAtom(notificationAtom);
    const qc = useQueryClient();
    const refresh = () => void qc.invalidateQueries({ queryKey: [...PRIVACY_NOTICE_KEY], type: "all" });

    const remove = useMutation<null, ApiClientError, string>({
        mutationFn: (id) => privacyNoticeService.remove(id),
        onSuccess: () => setNotif({ title: "Hapus Draf", message: "Draf dihapus" }),
        onSettled: refresh,
    });
    const approve = useMutation<ResponsePrivacyNoticeVersionDTO, ApiClientError, string>({
        mutationFn: (id) => privacyNoticeService.approve(id),
        onSuccess: () => setNotif({ title: "Setujui Versi", message: "Langkah disetujui" }),
        onSettled: refresh,
    });
    const reject = useMutation<ResponsePrivacyNoticeVersionDTO, ApiClientError, { id: string; body: RequestPrivacyNoticeRejectDTO }>({
        mutationFn: ({ id, body }) => privacyNoticeService.reject(id, body),
        onSuccess: () => setNotif({ title: "Tolak Versi", message: "Versi dikembalikan menjadi draf" }),
        onSettled: refresh,
    });
    return { remove, approve, reject };
}

/**
 * "Saya Sudah Membaca dan Memahami" (endpoint 10). It sends only `version_id` and `content_hash` (P-AC18, BR12): the
 * employee comes from the token. A 200 repeat is the same success as a 201 (P-AC35). A 409 `VERSION_NOT_CURRENT` reloads the
 * status so the page shows the new version (P-AC21); the page shows its own alert. The act-as refusal has its global toast.
 */
export function useActionPrivacyNoticeAcknowledge() {
    const setNotif = useSetAtom(notificationAtom);
    const setError = useSetAtom(errorAtom);
    const qc = useQueryClient();
    const acknowledge = useMutation<ResponseMePrivacyNoticeAcknowledgementDTO, ApiClientError, RequestMePrivacyNoticeAcknowledgementDTO>({
        mutationFn: ({ version_id, content_hash }) => privacyNoticeService.acknowledge({ version_id, content_hash }),
        onSuccess: () => {
            setNotif({ title: "Pemberitahuan Privasi", message: "Terima kasih. Konfirmasi Anda sudah tercatat." });
            void qc.invalidateQueries({ queryKey: [...PRIVACY_NOTICE_KEY], type: "all" });
        },
        onError: (err) => {
            const code = apiErrorCode(err);
            if (code === "VERSION_NOT_CURRENT") {
                void qc.invalidateQueries({ queryKey: [...privacyNoticeQueries.mine().queryKey], type: "all" });
                return;
            }
            if (code !== "ACT_AS_BLOCKED") setError({ message: err.message || "Konfirmasi gagal disimpan. Coba lagi." });
        },
    });
    return { acknowledge };
}
