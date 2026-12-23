// @vitest-environment jsdom
import { cleanup, render } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { MeProfilePage } from "@/features/me/components";

const idleMutation = vi.hoisted(() => ({ mutate: vi.fn(), mutateAsync: vi.fn(), isPending: false }));

vi.mock("@/features/me/use.me", () => ({
    useMe: () => ({
        isLoading: false,
        data: {
            account: { id: "a1", email: "staf.hr@example.com", status: "ACTIVE", role: { slug: "r", name: "R", division: { name: "D", slug: "d" }, position: { name: "P", slug: "p" } }, created_at: "2026-01-01" },
            profile: { first_name: "Pian", last_name: null, photo: null, phone: null, whatsapp: null },
        },
    }),
    useFormMe: () => ({ updateProfile: idleMutation, changePassword: idleMutation, uploadPhoto: idleMutation, deletePhoto: idleMutation }),
}));
vi.mock("@/features/me/use.me-username", () => ({ useFormMeUsername: () => ({ setUsername: idleMutation }) }));
vi.mock("@/features/auth/use.auth",() => ({ useActionAuth: () => ({ logout: idleMutation }) }));
vi.mock("@/components/providers/page-title", () => ({ usePageTitle: () => undefined }));
vi.mock("@/features/me/signature/components/signature-card", () => ({ SignatureCard: () => null }));
// The card has its own tests (`src/test/me/sessions/`); this test is about the photo.
vi.mock("@/features/me/sessions/components/sessions-card", () => ({ SessionsCard: () => null }));

afterEach(cleanup);

describe("MeProfilePage photo", () => {
    it("renders the photo without a decorative frame or storm for any account", () => {
        const { container } = render(<MeProfilePage />);
        expect(container.querySelector('[data-slot="zeus-frame"]')).toBeNull();
        expect(document.body.querySelector('[data-slot="zeus-storm"]')).toBeNull();
    });
});
