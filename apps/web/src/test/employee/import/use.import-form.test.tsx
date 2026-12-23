/** @vitest-environment jsdom */
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { act, renderHook, waitFor } from "@testing-library/react";
import { createStore, Provider } from "jotai";
import type { ReactNode } from "react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { IMPORT_FILE_ERROR_MESSAGES } from "@/components/import/import-error-messages";
import { IMPORT_RATE_LIMIT_MESSAGE } from "@/components/import/import-messages";
import { ApiClientError } from "@/lib/api-error";
import { errorAtom, notificationAtom } from "@/shared/store";

vi.mock("@/features/employee/import/import.service", () => ({
    upload: vi.fn(),
    submit: vi.fn(),
    approve: vi.fn(),
    reject: vi.fn(),
    cancel: vi.fn(),
    downloadCredentials: vi.fn(),
}));

import { EMPLOYEE_IMPORT_KEY } from "@/features/employee/import/import.queries";
import * as importService from "@/features/employee/import/import.service";
import { importErrorMessage, useActionImportBatch, useActionImportDownload, useFormImportUpload } from "@/features/employee/import/use.import-form";

const ID = "3f9a12bc-0d4e-4b7a-9c1e-5a6b7c8d9e0f";
const batch = { id: ID, status: "STAGED" } as never;

function makeWrapper() {
    const store = createStore();
    const qc = new QueryClient({ defaultOptions: { queries: { retry: false }, mutations: { retry: false } } });
    const invalidate = vi.spyOn(qc, "invalidateQueries");
    const wrapper = ({ children }: { children: ReactNode }) => (
        <Provider store={store}>
            <QueryClientProvider client={qc}>{children}</QueryClientProvider>
        </Provider>
    );
    return { store, invalidate, wrapper };
}

afterEach(() => vi.resetAllMocks());

const apiError = (status: number, message: string, code?: string) => new ApiClientError(status, message, code ? { code } : undefined);

describe("importErrorMessage: the Indonesian text of each code", () => {
    it("AC64 explains a changed content hash (409 IMPORT_CONTENT_CHANGED)", () => {
        expect(importErrorMessage(apiError(409, "x", "IMPORT_CONTENT_CHANGED"))).toContain("Isi batch berubah");
    });

    it("AC81 explains a 403 FORBIDDEN of a batch action", () => {
        expect(importErrorMessage(apiError(403, "x", "FORBIDDEN"))).toContain("pengunggah");
    });

    it("AC93 asks for the Talenta parameters (400 IMPORT_PARAMETERS_REQUIRED)", () => {
        expect(importErrorMessage(apiError(400, "x", "IMPORT_PARAMETERS_REQUIRED"))).toContain("perusahaan");
    });

    // BR61, AC141: the four file codes show the fixed Indonesian text of the shared map, never the English API message.
    // The four codes and the texts are listed here, so a lost code or a changed text of the map fails this test.
    it.each([
        [400, "IMPORT_FILE_INVALID", "Berkas tidak dapat dibaca sebagai CSV. Simpan ulang sebagai CSV, lalu unggah lagi."],
        [400, "IMPORT_HEADER_INVALID", "Judul kolom tidak sesuai templat. Unduh templat CSV, lalu isi ulang."],
        [413, "IMPORT_FILE_TOO_LARGE", "Berkas melebihi batas ukuran, 100 kolom, atau 4.096 byte per sel. Kecilkan berkas, lalu unggah lagi."],
        [413, "IMPORT_ROW_LIMIT", "Berkas melebihi batas jumlah baris. Pecah berkas, lalu unggah lagi."],
    ])("AC141 maps %i %s to its fixed text", (status, code, text) => {
        expect(importErrorMessage(apiError(status, "English API message", code))).toBe(text);
        expect(IMPORT_FILE_ERROR_MESSAGES[code as keyof typeof IMPORT_FILE_ERROR_MESSAGES]).toBe(text);
    });

    it("AC141 keeps the BFF message of a refusal that has no file code (for example PAYLOAD_TOO_LARGE)", () => {
        expect(importErrorMessage(apiError(413, "Berkas melebihi batas ukuran", "PAYLOAD_TOO_LARGE"))).toBe("Berkas melebihi batas ukuran");
    });

    it("does not read a code of the prototype as a file code", () => {
        expect(importErrorMessage(apiError(400, "Pesan server", "constructor"))).toBe("Pesan server");
    });

    it("shows the import rate limit text for a 429, not the English limiter text", () => {
        expect(importErrorMessage(apiError(429, "Too many requests"))).toBe(IMPORT_RATE_LIMIT_MESSAGE);
    });

    it("AB32 says that the credential file is gone (404)", () => {
        expect(importErrorMessage(apiError(404, "x"), "credentials")).toContain("satu kali");
    });

    it("keeps the API message for a code it does not know and for the act-as block", () => {
        expect(importErrorMessage(apiError(500, "Server rusak"))).toBe("Server rusak");
        expect(importErrorMessage(apiError(403, "Aksi ini tidak tersedia saat act-as", "ACT_AS_BLOCKED"))).toBe("Aksi ini tidak tersedia saat act-as");
    });
});

describe("useFormImportUpload", () => {
    it("AC46 AC93 uploads the file with the Talenta fields and invalidates the import root with type all", async () => {
        vi.mocked(importService.upload).mockResolvedValueOnce(batch);
        const { wrapper, invalidate } = makeWrapper();
        const { result } = renderHook(() => useFormImportUpload(), { wrapper });
        const file = new File(["x"], "a.csv");
        await act(async () => {
            await result.current.upload.mutateAsync({ file, params: { company_code: "MWSH", work_arrangement: "WFO" } });
        });
        expect(vi.mocked(importService.upload).mock.calls).toEqual([[file, { company_code: "MWSH", work_arrangement: "WFO" }]]);
        expect(invalidate).toHaveBeenCalledWith({ queryKey: EMPLOYEE_IMPORT_KEY, type: "all" });
    });

    it("sets no toast on a refusal: the form shows the message in its own place (DS-M)", async () => {
        vi.mocked(importService.upload).mockRejectedValueOnce(apiError(400, "Parameter wajib", "IMPORT_PARAMETERS_REQUIRED"));
        const { wrapper, store } = makeWrapper();
        const { result } = renderHook(() => useFormImportUpload(), { wrapper });
        await act(async () => {
            await result.current.upload.mutateAsync({ file: new File(["x"], "a.csv") }).catch(() => undefined);
        });
        await waitFor(() => expect(result.current.upload.error).toBeInstanceOf(ApiClientError));
        expect(store.get(errorAtom).message).toBe("");
    });
});

describe("useActionImportBatch", () => {
    it.each([
        ["submit", "Ajukan Impor", (r: ReturnType<typeof useActionImportBatch>) => r.submit.mutateAsync({ content_hash: "h", warnings_acknowledged: true }), "submit"],
        ["approve", "Setujui Impor", (r: ReturnType<typeof useActionImportBatch>) => r.approve.mutateAsync({ content_hash: "h" }), "approve"],
        ["reject", "Tolak Impor", (r: ReturnType<typeof useActionImportBatch>) => r.reject.mutateAsync({ reason: "Salah" }), "reject"],
        ["cancel", "Batalkan Impor", (r: ReturnType<typeof useActionImportBatch>) => r.cancel.mutateAsync(), "cancel"],
    ] as const)("%s calls the service with the id, notifies, and invalidates the import root with type all", async (_name, title, run, method) => {
        vi.mocked(importService[method]).mockResolvedValueOnce(batch);
        const { wrapper, store, invalidate } = makeWrapper();
        const { result } = renderHook(() => useActionImportBatch(ID), { wrapper });
        await act(async () => {
            await run(result.current);
        });
        expect(vi.mocked(importService[method]).mock.calls[0]?.[0]).toBe(ID);
        expect(store.get(notificationAtom).title).toBe(title);
        expect(invalidate).toHaveBeenCalledWith({ queryKey: EMPLOYEE_IMPORT_KEY, type: "all" });
    });

    it("AC64 a 409 IMPORT_CONTENT_CHANGED shows the message and reloads the batch", async () => {
        vi.mocked(importService.approve).mockRejectedValueOnce(apiError(409, "x", "IMPORT_CONTENT_CHANGED"));
        const { wrapper, store, invalidate } = makeWrapper();
        const { result } = renderHook(() => useActionImportBatch(ID), { wrapper });
        await act(async () => {
            await result.current.approve.mutateAsync({ content_hash: "old" }).catch(() => undefined);
        });
        expect(store.get(errorAtom).message).toContain("Isi batch berubah");
        expect(invalidate).toHaveBeenCalledWith({ queryKey: EMPLOYEE_IMPORT_KEY, type: "all" });
    });

    it("AC81 a 403 FORBIDDEN shows the message and does not reload", async () => {
        vi.mocked(importService.submit).mockRejectedValueOnce(apiError(403, "x", "FORBIDDEN"));
        const { wrapper, store, invalidate } = makeWrapper();
        const { result } = renderHook(() => useActionImportBatch(ID), { wrapper });
        await act(async () => {
            await result.current.submit.mutateAsync({ content_hash: "h", warnings_acknowledged: false }).catch(() => undefined);
        });
        expect(store.get(errorAtom).message).toContain("pengunggah");
        expect(invalidate).not.toHaveBeenCalled();
    });
});

describe("useActionImportDownload", () => {
    const file = { blob: new Blob(["a"]), filename: "k.csv" };

    it("the credentials download refreshes the batch, because the file is gone after it", async () => {
        vi.mocked(importService.downloadCredentials).mockResolvedValueOnce(file);
        const { wrapper, invalidate, store } = makeWrapper();
        const { result } = renderHook(() => useActionImportDownload(), { wrapper });
        await act(async () => {
            await result.current.credentials.mutateAsync(ID);
        });
        expect(vi.mocked(importService.downloadCredentials).mock.calls).toEqual([[ID]]);
        expect(invalidate).toHaveBeenCalledWith({ queryKey: EMPLOYEE_IMPORT_KEY, type: "all" });
        expect(store.get(notificationAtom).title).toBe("Unduh Kredensial");
    });

    it("AB32 a second download (404) shows the one-time message and refreshes the batch", async () => {
        vi.mocked(importService.downloadCredentials).mockRejectedValueOnce(apiError(404, "Berkas tidak ditemukan"));
        const { wrapper, invalidate, store } = makeWrapper();
        const { result } = renderHook(() => useActionImportDownload(), { wrapper });
        await act(async () => {
            await result.current.credentials.mutateAsync(ID).catch(() => undefined);
        });
        expect(store.get(errorAtom).message).toContain("satu kali");
        expect(invalidate).toHaveBeenCalledWith({ queryKey: EMPLOYEE_IMPORT_KEY, type: "all" });
    });
});
