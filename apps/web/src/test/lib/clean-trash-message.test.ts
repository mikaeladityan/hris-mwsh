import { describe, expect, it } from "vitest";
import { cleanTrashResultMessage } from "@/lib/clean-trash-message";

describe("cleanTrashResultMessage (Kosongkan Sampah toast)", () => {
    it("shows only the deleted line when nothing stayed in Sampah", () => {
        expect(cleanTrashResultMessage({ count: 1 }, "produk", "punya data issuance")).toBe("1 produk dihapus permanen");
        expect(cleanTrashResultMessage({ count: 3, skipped: 0 }, "produk", "punya data issuance")).toBe("3 produk dihapus permanen");
    });

    it("adds the kept line with the reason when items stayed in Sampah", () => {
        expect(cleanTrashResultMessage({ count: 1, skipped: 2 }, "produk", "punya data issuance atau resep")).toBe(
            "1 produk dihapus permanen. 2 produk tetap di Sampah karena punya data issuance atau resep.",
        );
    });

    it("counts a missing skipped value as 0", () => {
        expect(cleanTrashResultMessage({ count: 2 }, "bahan baku", "dipakai di resep")).toBe("2 bahan baku dihapus permanen");
    });

    it("replaces the deleted line with the given sentence when nothing was deleted and items stayed", () => {
        expect(cleanTrashResultMessage({ count: 0, skipped: 2 }, "gudang", "punya riwayat stok item", "Tidak ada gudang yang dihapus.")).toBe(
            "Tidak ada gudang yang dihapus. 2 gudang tetap di Sampah karena punya riwayat stok item.",
        );
    });

    it("keeps the deleted line when nothing was deleted and nothing stayed, even with a replacement sentence", () => {
        expect(cleanTrashResultMessage({ count: 0, skipped: 0 }, "gudang", "punya riwayat stok item", "Tidak ada gudang yang dihapus.")).toBe(
            "0 gudang dihapus permanen",
        );
    });

    it("keeps the count line for items when nothing was deleted and items stayed and no replacement is given", () => {
        expect(cleanTrashResultMessage({ count: 0, skipped: 1 }, "produk", "punya data issuance")).toBe(
            "0 produk dihapus permanen. 1 produk tetap di Sampah karena punya data issuance.",
        );
    });
});
