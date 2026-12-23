/** @vitest-environment jsdom */
// T81, AC152 to AC155 (BR63): the install card of `/me/schedule` and the item on `/me`. The real card, hook, and helpers; fakes for
// the browser: the user agent, the display mode, `beforeinstallprompt`, `appinstalled`, the clock, and the storage.
import { act, cleanup, fireEvent, render, screen } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { InstallAppItem } from "@/components/employee-shell/install-app-item";
import { InstallCard } from "@/components/employee-shell/install-card";
import { INSTALL_CLOSED_KEY } from "@/lib/pwa-install";

const NOW = new Date("2027-03-08T03:00:00Z").getTime();
const DAY_MS = 86_400_000;
const UA = {
    androidChrome: "Mozilla/5.0 (Linux; Android 14; Pixel 8) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/126.0.0.0 Mobile Safari/537.36",
    iosSafari: "Mozilla/5.0 (iPhone; CPU iPhone OS 17_5 like Mac OS X) AppleWebKit/605.1.15 (KHTML, like Gecko) Version/17.5 Mobile/15E148 Safari/604.1",
    iosChrome: "Mozilla/5.0 (iPhone; CPU iPhone OS 17_5 like Mac OS X) AppleWebKit/605.1.15 (KHTML, like Gecko) CriOS/126.0.0.0 Mobile/15E148 Safari/604.1",
    desktop: "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/126.0.0.0 Safari/537.36",
    desktopEdge: "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/126.0.0.0 Safari/537.36 Edg/126.0.0.0",
    desktopFirefox: "Mozilla/5.0 (Macintosh; Intel Mac OS X 10.15; rv:127.0) Gecko/20100101 Firefox/127.0",
    desktopSafari: "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/605.1.15 (KHTML, like Gecko) Version/17.5 Safari/605.1.15",
};

function setBrowser({ userAgent, standalone = false, iosStandalone }: { userAgent: string; standalone?: boolean; iosStandalone?: boolean }) {
    Object.defineProperty(navigator, "userAgent", { configurable: true, value: userAgent });
    Object.defineProperty(navigator, "standalone", { configurable: true, value: iosStandalone });
    window.matchMedia = vi.fn((query: string) => ({ matches: standalone && query.includes("standalone") })) as unknown as typeof window.matchMedia;
}

function installPrompt(outcome: "accepted" | "dismissed") {
    const event = new Event("beforeinstallprompt", { cancelable: true }) as Event & { prompt: () => Promise<void>; userChoice: Promise<{ outcome: string }> };
    event.prompt = vi.fn(() => Promise.resolve());
    event.userChoice = Promise.resolve({ outcome });
    return event;
}

const fire = (event: Event) => act(() => void window.dispatchEvent(event));

beforeEach(() => {
    vi.useFakeTimers({ toFake: ["setTimeout", "clearTimeout", "Date"] });
    vi.setSystemTime(NOW);
    window.localStorage.clear();
    setBrowser({ userAgent: UA.androidChrome });
});
afterEach(() => {
    cleanup();
    vi.useRealTimers();
    vi.clearAllMocks();
});

describe("AC152: Android Chrome, the saved prompt", () => {
    it("shows the button after the event, runs prompt() once, and an accepted install hides the card", async () => {
        render(<InstallCard />);
        const event = installPrompt("accepted");
        fire(event);

        expect(screen.getByText("Pasang aplikasi di layar utama agar jadwal terbuka lebih cepat, tanpa membuka peramban.")).toBeTruthy();
        await act(async () => {
            fireEvent.click(screen.getByRole("button", { name: "Pasang Aplikasi" }));
            await Promise.resolve();
            await Promise.resolve();
        });

        expect(event.prompt).toHaveBeenCalledTimes(1);
        expect(screen.queryByTestId("install-card")).toBeNull();
        expect(window.localStorage.getItem(INSTALL_CLOSED_KEY)).toBeNull();
    });

    it("a dismissed prompt counts as closed for 14 days", async () => {
        render(<InstallCard />);
        fire(installPrompt("dismissed"));

        await act(async () => {
            fireEvent.click(screen.getByRole("button", { name: "Pasang Aplikasi" }));
            await Promise.resolve();
            await Promise.resolve();
        });

        expect(screen.queryByTestId("install-card")).toBeNull();
        expect(window.localStorage.getItem(INSTALL_CLOSED_KEY)).toBe(String(NOW + 14 * DAY_MS));
    });

    it("the event appinstalled hides the card at once and clears the saved time", () => {
        window.localStorage.setItem(INSTALL_CLOSED_KEY, String(NOW - 1));
        render(<InstallCard />);
        fire(installPrompt("accepted"));
        expect(screen.getByTestId("install-card")).toBeTruthy();

        fire(new Event("appinstalled"));

        expect(screen.queryByTestId("install-card")).toBeNull();
        expect(window.localStorage.getItem(INSTALL_CLOSED_KEY)).toBeNull();
    });

    it("never renders in the standalone display mode, also with the event", () => {
        setBrowser({ userAgent: UA.androidChrome, standalone: true });
        render(<InstallCard />);

        fire(installPrompt("accepted"));
        act(() => void vi.advanceTimersByTime(5000));

        expect(screen.queryByTestId("install-card")).toBeNull();
    });

    it("renders nothing in a browser that cannot install the app (Firefox, Safari on a Mac)", () => {
        for (const userAgent of [UA.desktopFirefox, UA.desktopSafari]) {
            setBrowser({ userAgent });
            const { unmount } = render(<InstallCard />);
            act(() => void vi.advanceTimersByTime(5000));

            expect(screen.queryByTestId("install-card")).toBeNull();
            unmount();
        }
    });
});

describe("AC153: iOS Safari", () => {
    it("shows the three steps with the two icons and no button", () => {
        setBrowser({ userAgent: UA.iosSafari });
        render(<InstallCard />);

        const card = screen.getByTestId("install-card");
        expect(card.textContent).toContain("Pasang aplikasi di layar utama.");
        expect(card.querySelectorAll("li")).toHaveLength(3);
        expect(screen.getByLabelText("ikon Bagikan: kotak dengan panah ke atas")).toBeTruthy();
        expect(screen.getByLabelText("ikon Tambah ke Layar Utama: tanda plus dalam kotak")).toBeTruthy();
        expect(screen.queryByRole("button", { name: "Pasang Aplikasi" })).toBeNull();
    });

    it("shows nothing when navigator.standalone is true", () => {
        setBrowser({ userAgent: UA.iosSafari, iosStandalone: true });
        render(<InstallCard />);

        expect(screen.queryByTestId("install-card")).toBeNull();
    });

    it("shows nothing in another browser on iOS", () => {
        setBrowser({ userAgent: UA.iosChrome });
        render(<InstallCard />);
        act(() => void vi.advanceTimersByTime(5000));

        expect(screen.queryByTestId("install-card")).toBeNull();
    });
});

describe("AC154: Tutup, the banner slot, and the item on /me", () => {
    it("Tutup saves now + 14 days; the card stays away until then and shows again after", () => {
        const first = render(<InstallCard />);
        fire(installPrompt("accepted"));

        fireEvent.click(screen.getByRole("button", { name: "Tutup" }));

        expect(screen.queryByTestId("install-card")).toBeNull();
        expect(window.localStorage.getItem(INSTALL_CLOSED_KEY)).toBe(String(NOW + 14 * DAY_MS));
        first.unmount();

        vi.setSystemTime(NOW + 14 * DAY_MS - 1000);
        render(<InstallCard />);
        fire(installPrompt("accepted"));
        expect(screen.queryByTestId("install-card")).toBeNull();
        cleanup();

        vi.setSystemTime(NOW + 14 * DAY_MS + 1000);
        render(<InstallCard />);
        fire(installPrompt("accepted"));
        expect(screen.getByTestId("install-card")).toBeTruthy();
    });

    it("waits while another banner holds the slot (one strip for each page)", () => {
        render(<InstallCard blocked />);
        fire(installPrompt("accepted"));

        expect(screen.queryByTestId("install-card")).toBeNull();
    });

    it("the item Pasang Aplikasi still shows inside the 14 days and runs the prompt", async () => {
        window.localStorage.setItem(INSTALL_CLOSED_KEY, String(NOW + 5 * DAY_MS));
        render(<InstallAppItem rowClass="row" />);
        const event = installPrompt("accepted");
        fire(event);

        await act(async () => {
            fireEvent.click(screen.getByRole("button", { name: /Pasang Aplikasi/ }));
            await Promise.resolve();
            await Promise.resolve();
        });

        expect(event.prompt).toHaveBeenCalledTimes(1);
    });

    it("the item opens the steps in a sheet on iOS Safari and hides in the installed app", () => {
        setBrowser({ userAgent: UA.iosSafari });
        const view = render(<InstallAppItem rowClass="row" />);

        fireEvent.click(screen.getByRole("button", { name: /Pasang Aplikasi/ }));
        expect(screen.getByText("Tambah ke Layar Utama", { selector: "strong" })).toBeTruthy();
        view.unmount();

        setBrowser({ userAgent: UA.iosSafari, iosStandalone: true });
        render(<InstallAppItem rowClass="row" />);
        expect(screen.queryByRole("button", { name: /Pasang Aplikasi/ })).toBeNull();
    });
});

describe("AC155: the manual hint", () => {
    it("shows the hint after 3 seconds without the event, and the button when the event comes later", () => {
        render(<InstallCard />);

        act(() => void vi.advanceTimersByTime(2999));
        expect(screen.queryByTestId("install-card")).toBeNull();

        act(() => void vi.advanceTimersByTime(1));
        expect(screen.getByText("Buka menu peramban, lalu pilih Pasang aplikasi atau Tambahkan ke layar utama.")).toBeTruthy();
        expect(screen.queryByRole("button", { name: "Pasang Aplikasi" })).toBeNull();

        fire(installPrompt("accepted"));
        expect(screen.getByRole("button", { name: "Pasang Aplikasi" })).toBeTruthy();
        expect(screen.queryByText(/Buka menu peramban/)).toBeNull();
    });

    it("shows the same hint in a Chromium browser on a computer (Chrome, Edge) that fires no event", () => {
        for (const userAgent of [UA.desktop, UA.desktopEdge]) {
            setBrowser({ userAgent });
            const { unmount } = render(<InstallCard />);

            act(() => void vi.advanceTimersByTime(2999));
            expect(screen.queryByTestId("install-card")).toBeNull();
            act(() => void vi.advanceTimersByTime(1));
            expect(screen.getByText(/Buka menu peramban/)).toBeTruthy();
            expect(screen.queryByRole("button", { name: "Pasang Aplikasi" })).toBeNull();
            unmount();
        }
    });

    it("the item on Akun shows the hint in a sheet when the event does not fire, also in Chrome on a computer", () => {
        setBrowser({ userAgent: UA.desktop });
        render(<InstallAppItem rowClass="row" />);
        expect(screen.queryByRole("button", { name: /Pasang Aplikasi/ })).toBeNull();

        act(() => void vi.advanceTimersByTime(3000));
        fireEvent.click(screen.getByRole("button", { name: /Pasang Aplikasi/ }));

        expect(screen.getByText(/Buka menu peramban/)).toBeTruthy();
    });

    it("the hint can be closed like the card", () => {
        render(<InstallCard />);
        act(() => void vi.advanceTimersByTime(3000));

        fireEvent.click(screen.getByRole("button", { name: "Tutup" }));

        expect(screen.queryByTestId("install-card")).toBeNull();
        // The fake clock moved 3 seconds while the page waited.
        expect(window.localStorage.getItem(INSTALL_CLOSED_KEY)).toBe(String(NOW + 3000 + 14 * DAY_MS));
    });
});
