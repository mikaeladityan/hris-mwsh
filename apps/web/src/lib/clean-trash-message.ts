/**
 * The result toast of Kosongkan Sampah. `noun` is the lowercase entity name ("produk", "gudang").
 * `reason` names why the skipped items stayed in Sampah. `skipped` is optional on the wire, so a missing value counts as 0.
 * `nothingDeleted` replaces the first sentence only when no item was deleted and some stayed in Sampah.
 */
export function cleanTrashResultMessage(
    result: { count: number; skipped?: number },
    noun: string,
    reason: string,
    nothingDeleted?: string,
): string {
    const skipped = result.skipped ?? 0;
    if (skipped === 0) return `${result.count} ${noun} dihapus permanen`;
    const kept = `${skipped} ${noun} tetap di Sampah karena ${reason}.`;
    if (result.count === 0 && nothingDeleted !== undefined) return `${nothingDeleted} ${kept}`;
    return `${result.count} ${noun} dihapus permanen. ${kept}`;
}
