// @vitest-environment jsdom
import { beforeEach, describe, expect, test, vi } from "vitest";
import { fireEvent, render, screen, waitFor } from "@testing-library/react";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";

vi.mock("@/features/rbac/division/use.division", () => ({ useFormDivision: vi.fn() }));

import { DivisionCreateDialog } from "@/features/rbac/division/components/division-create-dialog";
import { useFormDivision } from "@/features/rbac/division/use.division";

const PARENT_ID = "00000000-0000-4000-8000-000000000001";
const createMutateAsync = vi.fn();

function renderDialog(parent: { id: string; name: string } | null) {
    const queryClient = new QueryClient({ defaultOptions: { queries: { retry: false } } });
    return render(
        <QueryClientProvider client={queryClient}>
            <DivisionCreateDialog open onOpenChange={() => {}} parent={parent} />
        </QueryClientProvider>,
    );
}

describe("DivisionCreateDialog", () => {
    beforeEach(() => {
        vi.clearAllMocks();
        createMutateAsync.mockResolvedValue({});
        vi.mocked(useFormDivision).mockReturnValue({
            create: { mutateAsync: createMutateAsync, isPending: false },
            update: { mutateAsync: vi.fn(), isPending: false },
        } as never);
    });

    test("creates a top-level Division with only the name", async () => {
        renderDialog(null);
        expect(screen.getByRole("dialog", { name: "Tambah Divisi Puncak" })).toBeDefined();
        fireEvent.change(screen.getByLabelText(/NAMA DIVISI/), { target: { value: "Operasional" } });
        fireEvent.click(screen.getByRole("button", { name: "Simpan" }));
        await waitFor(() => expect(createMutateAsync).toHaveBeenCalledWith({ name: "Operasional" }));
        expect(createMutateAsync.mock.calls[0]?.[0]).not.toHaveProperty("slug");
    });

    test("creates a sub-division under the given parent", async () => {
        renderDialog({ id: PARENT_ID, name: "Operasional" });
        expect(screen.getByRole("dialog", { name: "Tambah Sub-divisi" })).toBeDefined();
        fireEvent.change(screen.getByLabelText(/NAMA DIVISI/), { target: { value: "Keuangan" } });
        fireEvent.click(screen.getByRole("button", { name: "Simpan" }));
        await waitFor(() => expect(createMutateAsync).toHaveBeenCalledWith({ name: "Keuangan", parent_id: PARENT_ID }));
    });
});
