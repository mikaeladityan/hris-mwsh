/** @vitest-environment jsdom */
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { act, fireEvent, render, screen, waitFor, within } from "@testing-library/react";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { Provider as JotaiProvider } from "jotai";
import { createStore } from "jotai/vanilla";

const getSignatureMock = vi.fn();
const uploadSignatureMock = vi.fn();
const deleteSignatureMock = vi.fn();
vi.mock("@/features/me/signature/signature.service", () => ({
    getSignature: (...a: unknown[]) => getSignatureMock(...a),
    uploadSignature: (...a: unknown[]) => uploadSignatureMock(...a),
    deleteSignature: (...a: unknown[]) => deleteSignatureMock(...a),
}));

import { SignatureCard } from "@/features/me/signature/components/signature-card";
import { ApiClientError } from "@/lib/api-error";
import { errorAtom } from "@/shared/store";

const SIG = { id: "sig-1", url: "https://cdn.example.com/a.webp", created_at: new Date() };
const SIG2 = { id: "sig-2", url: "https://cdn.example.com/b.webp", created_at: new Date() };

let client: QueryClient;
let store: ReturnType<typeof createStore>;
const unhandled = vi.fn();

beforeEach(() => {
    client = new QueryClient({ defaultOptions: { queries: { retry: false }, mutations: { retry: false } } });
    store = createStore();
    getSignatureMock.mockResolvedValue(SIG);
    process.on("unhandledRejection", unhandled);
});
afterEach(() => {
    process.off("unhandledRejection", unhandled);
    vi.clearAllMocks();
    client.clear();
});

function renderCard() {
    return render(
        <JotaiProvider store={store}>
            <QueryClientProvider client={client}>
                <SignatureCard />
            </QueryClientProvider>
        </JotaiProvider>,
    );
}

function pickFile(file: File) {
    fireEvent.change(screen.getByLabelText("Pilih file tanda tangan"), { target: { files: [file] } });
}

const png = (name = "ttd.png", size = 10) => new File([new Uint8Array(size)], name, { type: "image/png" });

describe("SignatureCard states", () => {
    it("holds the anchor of the Beranda shortcut /me#tanda-tangan (schedule AC160)", () => {
        const { container } = renderCard();
        expect(container.querySelector("#tanda-tangan")?.textContent).toContain("Tanda Tangan");
    });

    it("shows the empty state with an Upload button and no delete action (criterion 1)", async () => {
        getSignatureMock.mockResolvedValue(null);
        renderCard();

        expect(await screen.findByText("Belum ada tanda tangan")).toBeTruthy();
        expect(screen.getByRole("button", { name: "Upload" })).toBeTruthy();
        expect(screen.queryByRole("button", { name: "Hapus" })).toBeNull();
        expect(screen.queryByRole("img", { name: "Tanda tangan" })).toBeNull();
    });

    it("shows the preview with Ganti and Hapus when a signature is active", async () => {
        renderCard();

        const img = await screen.findByRole("img", { name: "Tanda tangan" });
        expect(img.getAttribute("src")).toBe(SIG.url);
        expect(screen.getByRole("button", { name: "Ganti" })).toBeTruthy();
        expect(screen.getByRole("button", { name: "Hapus" })).toBeTruthy();
    });

    it("shows the load error with a reload that recovers", async () => {
        getSignatureMock.mockRejectedValueOnce(new ApiClientError(502, "Storage tidak tersedia"));
        renderCard();

        expect(await screen.findByText("Tanda tangan gagal dimuat")).toBeTruthy();
        expect(screen.queryByRole("button", { name: "Upload" })).toBeNull();

        fireEvent.click(screen.getByRole("button", { name: "Muat ulang" }));
        expect(await screen.findByRole("img", { name: "Tanda tangan" })).toBeTruthy();
    });

    it("refetches once on an image error, then shows the failure state", async () => {
        renderCard();
        const img = await screen.findByRole("img", { name: "Tanda tangan" });

        fireEvent.error(img);
        await waitFor(() => expect(getSignatureMock).toHaveBeenCalledTimes(2));
        fireEvent.error(await screen.findByRole("img", { name: "Tanda tangan" }));

        expect(await screen.findByText("Tanda tangan gagal dimuat")).toBeTruthy();
        expect(getSignatureMock).toHaveBeenCalledTimes(2);
    });
});

describe("SignatureCard upload", () => {
    it("uploads from the empty state and shows the preview (criterion 2)", async () => {
        getSignatureMock.mockResolvedValueOnce(null).mockResolvedValue(SIG);
        uploadSignatureMock.mockResolvedValueOnce(SIG);
        renderCard();
        await screen.findByText("Belum ada tanda tangan");

        const file = png();
        pickFile(file);

        await waitFor(() => expect(uploadSignatureMock).toHaveBeenCalledWith(file));
        const img = await screen.findByRole("img", { name: "Tanda tangan" });
        expect(img.getAttribute("src")).toBe(SIG.url);
        expect(screen.getByRole("button", { name: "Ganti" })).toBeTruthy();
    });

    it("replaces the active signature and swaps the preview (criterion 3)", async () => {
        getSignatureMock.mockResolvedValueOnce(SIG).mockResolvedValue(SIG2);
        uploadSignatureMock.mockResolvedValueOnce(SIG2);
        renderCard();
        await screen.findByRole("img", { name: "Tanda tangan" });

        pickFile(png("baru.png"));

        await waitFor(() =>
            expect(screen.getByRole("img", { name: "Tanda tangan" }).getAttribute("src")).toBe(SIG2.url),
        );
    });

    it("rejects an unsupported type on the client with a clear message (criterion 5)", async () => {
        renderCard();
        await screen.findByRole("img", { name: "Tanda tangan" });

        pickFile(new File(["x"], "ttd.gif", { type: "image/gif" }));

        expect(store.get(errorAtom)).toMatchObject({ message: "Format tanda tangan harus PNG, JPEG, atau WebP" });
        expect(uploadSignatureMock).not.toHaveBeenCalled();
        expect(screen.getByRole("img", { name: "Tanda tangan" }).getAttribute("src")).toBe(SIG.url);
    });

    it("rejects a file over 2 MB on the client with a clear message (criterion 5)", async () => {
        renderCard();
        await screen.findByRole("img", { name: "Tanda tangan" });

        pickFile(png("besar.png", 2 * 1024 * 1024 + 1));

        expect(store.get(errorAtom)).toMatchObject({ message: "Ukuran tanda tangan maksimal 2 MB" });
        expect(uploadSignatureMock).not.toHaveBeenCalled();
    });

    it("keeps the active preview when the server rejects the upload (criterion 5)", async () => {
        uploadSignatureMock.mockRejectedValueOnce(new ApiClientError(422, "Format tanda tangan tidak didukung"));
        renderCard();
        await screen.findByRole("img", { name: "Tanda tangan" });

        pickFile(png());

        await waitFor(() => expect(store.get(errorAtom)).toMatchObject({ message: "Format tanda tangan tidak didukung" }));
        expect(screen.getByRole("img", { name: "Tanda tangan" }).getAttribute("src")).toBe(SIG.url);
        expect(screen.getByRole("button", { name: "Ganti" })).toHaveProperty("disabled", false);
    });
});

describe("SignatureCard delete", () => {
    it("closes the dialog and returns to the empty state after a successful delete (criterion 4)", async () => {
        getSignatureMock.mockResolvedValueOnce(SIG).mockResolvedValue(null);
        deleteSignatureMock.mockResolvedValueOnce(undefined);
        renderCard();

        fireEvent.click(await screen.findByRole("button", { name: "Hapus" }));
        const dialog = await screen.findByRole("dialog");
        fireEvent.click(within(dialog).getByRole("button", { name: "Hapus" }));

        expect(await screen.findByText("Belum ada tanda tangan")).toBeTruthy();
        await waitFor(() => expect(screen.queryByRole("dialog")).toBeNull());
        expect(deleteSignatureMock).toHaveBeenCalledTimes(1);
    });

    it("cancel closes the dialog without deleting", async () => {
        renderCard();

        fireEvent.click(await screen.findByRole("button", { name: "Hapus" }));
        const dialog = await screen.findByRole("dialog");
        fireEvent.click(within(dialog).getByRole("button", { name: "Batal" }));

        await waitFor(() => expect(screen.queryByRole("dialog")).toBeNull());
        expect(deleteSignatureMock).not.toHaveBeenCalled();
        expect(screen.getByRole("img", { name: "Tanda tangan" })).toBeTruthy();
    });

    it("keeps the dialog open and surfaces the error once when DELETE fails", async () => {
        deleteSignatureMock.mockRejectedValueOnce(new ApiClientError(500, "Gagal menghapus tanda tangan"));
        renderCard();

        fireEvent.click(await screen.findByRole("button", { name: "Hapus" }));
        const dialog = await screen.findByRole("dialog");
        fireEvent.click(within(dialog).getByRole("button", { name: "Hapus" }));

        await waitFor(() => expect(store.get(errorAtom)).toMatchObject({ message: "Gagal menghapus tanda tangan" }));
        await act(() => new Promise((resolve) => setTimeout(resolve, 0)));

        expect(unhandled).not.toHaveBeenCalled();
        expect(screen.getByRole("dialog")).toBeTruthy();
        expect(within(screen.getByRole("dialog")).getByRole("button", { name: "Hapus" })).toHaveProperty("disabled", false);
    });
});
