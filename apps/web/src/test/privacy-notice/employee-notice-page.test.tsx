// @vitest-environment jsdom
// T40: the employee page /me/privacy-notice (P-AC13, P-AC16, P-AC20, P-AC21, P-AC35, P-AC36, P-AC38, P-AC39).
import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { EmployeeNoticePage } from "@/features/privacy-notice/components/employee-notice-page";
import { ApiClientError } from "@/lib/api-error";
import type { ResponseMePrivacyNoticeDTO } from "@/lib/contract-types";

const state = vi.hoisted(() => ({
    mine: {} as Record<string, unknown>,
    ack: {} as Record<string, unknown>,
    mutate: vi.fn(),
    refetch: vi.fn(),
}));

vi.mock("@/components/providers/page-title", () => ({ usePageTitle: vi.fn() }));
vi.mock("@/features/privacy-notice/use.privacy-notice", () => ({
    useMePrivacyNotice: () => state.mine,
    useActionPrivacyNoticeAcknowledge: () => ({ acknowledge: state.ack }),
}));

const HASH = "b".repeat(64);
const version = (over: Record<string, unknown> = {}) => ({
    id: "v-4",
    version_no: 4,
    title: "Pemberitahuan Privasi Karyawan",
    body: "Baris satu.\nBaris dua.",
    published_at: "2027-03-01T03:00:00.000Z",
    content_hash: HASH,
    ...over,
});
const status = (over: Partial<ResponseMePrivacyNoticeDTO> = {}): ResponseMePrivacyNoticeDTO => ({
    applicable: true,
    required: true,
    compliant: false,
    grace_ends_on: null,
    required_version_id: "v-4",
    version: version(),
    acknowledged_at: null,
    ...over,
});
const loaded = (data: ResponseMePrivacyNoticeDTO) => ({ data, isLoading: false, isError: false, refetch: state.refetch });
const idleAck = () => ({ mutate: state.mutate, isPending: false, isSuccess: false, error: null, data: undefined });
const button = () => screen.queryByRole("button", { name: "Saya Sudah Membaca dan Memahami" });

beforeEach(() => {
    state.mutate.mockReset();
    state.refetch.mockReset();
    state.mine = loaded(status());
    state.ack = idleAck();
});
afterEach(cleanup);

describe("P-AC21: the button", () => {
    it("shows only when required is true and compliant is false, and sends the shown version and hash", () => {
        render(<EmployeeNoticePage />);
        fireEvent.click(button()!);
        expect(state.mutate).toHaveBeenCalledWith({ version_id: "v-4", content_hash: HASH });
    });

    it("shows the text as plain text with its line breaks kept", () => {
        const { container } = render(<EmployeeNoticePage />);
        const body = screen.getByText(/Baris satu/);
        expect(body.className).toContain("whitespace-pre-wrap");
        expect(container.querySelector("script")).toBeNull();
    });

    it("disables the button while the request runs", () => {
        state.ack = { ...idleAck(), isPending: true };
        render(<EmployeeNoticePage />);
        expect((screen.getByRole("button", { name: "Menyimpan..." }) as HTMLButtonElement).disabled).toBe(true);
    });

    it("hides the button when compliant is true or required is false", () => {
        state.mine = loaded(status({ compliant: true, acknowledged_at: "2027-03-02T01:00:00.000Z" }));
        const { unmount } = render(<EmployeeNoticePage />);
        expect(button()).toBeNull();
        unmount();
        state.mine = loaded(status({ required: false, compliant: true }));
        render(<EmployeeNoticePage />);
        expect(button()).toBeNull();
    });
});

describe("the acknowledged and nothing-required states", () => {
    it("shows the acknowledged state with the version and the date, the text, and no button", () => {
        state.mine = loaded(status({ compliant: true, acknowledged_at: "2027-03-02T01:00:00.000Z" }));
        render(<EmployeeNoticePage />);
        expect(screen.getByText(/Pemberitahuan versi 4 sudah Anda akui pada/)).toBeTruthy();
        expect(screen.getByText(/Baris satu/)).toBeTruthy();
        expect(button()).toBeNull();
    });

    it("shows 'nothing required' and the published text read-only", () => {
        state.mine = loaded(status({ required: false, compliant: true, required_version_id: null }));
        render(<EmployeeNoticePage />);
        expect(screen.getByText("Tidak ada pemberitahuan baru yang perlu Anda baca.")).toBeTruthy();
        expect(screen.getByText(/Baris satu/)).toBeTruthy();
        expect(button()).toBeNull();
    });

    it("shows 'nothing required' with no text when no version is published", () => {
        state.mine = loaded(status({ required: false, compliant: true, required_version_id: null, version: null }));
        render(<EmployeeNoticePage />);
        expect(screen.getByText("Tidak ada pemberitahuan baru yang perlu Anda baca.")).toBeTruthy();
    });
});

describe("P-AC13 and P-AC20: no employee", () => {
    it("shows the no-employee text and no button", () => {
        state.mine = loaded(status({ applicable: false, required: false, compliant: true, version: null, required_version_id: null }));
        render(<EmployeeNoticePage />);
        expect(screen.getByText("Akun ini tidak terhubung ke karyawan.")).toBeTruthy();
        expect(button()).toBeNull();
    });
});

describe("P-AC16 and P-AC38: the grace state", () => {
    it("shows an Alert with the date from grace_ends_on, the text, and no button", () => {
        state.mine = loaded(status({ required: true, compliant: true, acknowledged_at: null, grace_ends_on: "2027-03-08" }));
        render(<EmployeeNoticePage />);
        expect(screen.getByText("Pemberitahuan versi 4 mulai wajib diakui pada 08/03/2027.")).toBeTruthy();
        expect(screen.getByText(/Baris satu/)).toBeTruthy();
        expect(button()).toBeNull();
    });
});

// q2-F1: compliant with no date and no acknowledgement of the shown version (a newer minor version, P-AC37) is not grace.
describe("compliant without a grace date", () => {
    it("shows no grace Alert and no button, and the text stays readable", () => {
        state.mine = loaded(status({ required: true, compliant: true, acknowledged_at: null, grace_ends_on: null }));
        render(<EmployeeNoticePage />);
        expect(screen.queryByText(/mulai wajib diakui/)).toBeNull();
        expect(button()).toBeNull();
        expect(screen.getByText(/Baris satu/)).toBeTruthy();
    });
});

describe("P-AC39: D = 0 has no reminder", () => {
    it("shows the button at once and no grace Alert when compliant is false", () => {
        render(<EmployeeNoticePage />);
        expect(button()).toBeTruthy();
        expect(screen.queryByText(/mulai wajib diakui/)).toBeNull();
    });
});

describe("P-AC21 and P-AC36: a stale version", () => {
    it("shows the alert 'Pemberitahuan diperbarui. Baca versi terbaru.' after a 409 VERSION_NOT_CURRENT", () => {
        state.ack = { ...idleAck(), error: new ApiClientError(409, "x", { code: "VERSION_NOT_CURRENT" }) };
        render(<EmployeeNoticePage />);
        expect(screen.getByText("Pemberitahuan diperbarui. Baca versi terbaru.")).toBeTruthy();
    });
});

describe("P-AC35: the success state", () => {
    it("shows the same success text for a 200 repeat as for a 201, with no button", () => {
        state.ack = { ...idleAck(), isSuccess: true, data: { id: "k", version_id: "v-4", content_hash: HASH, acknowledged_at: "2027-03-05T02:00:00.000Z" } };
        render(<EmployeeNoticePage />);
        expect(screen.getByText(/Terima kasih\. Pengakuan Anda tercatat pada/)).toBeTruthy();
        expect(button()).toBeNull();
    });
});

describe("loading and error", () => {
    it("shows a skeleton while it loads and a retry on error", () => {
        state.mine = { data: undefined, isLoading: true, isError: false, refetch: state.refetch };
        const { unmount } = render(<EmployeeNoticePage />);
        expect(screen.getByTestId("employee-notice-skeleton")).toBeTruthy();
        unmount();
        state.mine = { data: undefined, isLoading: false, isError: true, refetch: state.refetch };
        render(<EmployeeNoticePage />);
        fireEvent.click(screen.getByRole("button", { name: "Muat lagi" }));
        expect(state.refetch).toHaveBeenCalledTimes(1);
    });
});
