/** @vitest-environment jsdom */
// AC164 (schedule BR65; employee BR58, BR59): one form and one button for the profile and the username. The fakes are the service calls only.
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { cleanup, fireEvent, render, screen, waitFor } from "@testing-library/react";
import { Provider as JotaiProvider } from "jotai";
import { createStore } from "jotai/vanilla";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { ApiClientError } from "@/lib/api-error";
import type { ResponseMeProfileDTO } from "@/lib/contract-types";

const mocks = vi.hoisted(() => ({ calls: [] as unknown[][], updateProfile: vi.fn(), setUsername: vi.fn() }));
vi.mock("@/features/me/me.service", () => ({ updateProfile: mocks.updateProfile, setUsername: mocks.setUsername }));

import { EmployeeProfileForm } from "@/features/me/components/employee-profile-form";

const FUTURE = "2027-01-15T03:00:00Z";
const meOf = (username: string | null, next: string | null = null) =>
  ({
    account: { username, username_next_change_at: next },
    profile: { first_name: "Karyawan", last_name: "Contoh", phone: "081200000000", whatsapp: null, photo: null },
  }) as ResponseMeProfileDTO; // reason: the form reads only these fields

function show(me: ResponseMeProfileDTO) {
  const client = new QueryClient({ defaultOptions: { queries: { retry: false }, mutations: { retry: false } } });
  render(
    <QueryClientProvider client={client}>
      <JotaiProvider store={createStore()}>
        <EmployeeProfileForm me={me} />
      </JotaiProvider>
    </QueryClientProvider>,
  );
}
const field = (name: RegExp) => screen.getByLabelText(name) as HTMLInputElement;
const type = (name: RegExp, value: string) => fireEvent.change(field(name), { target: { value } });
const save = () => fireEvent.click(screen.getByRole("button", { name: "Simpan" }));
const PROFILE = { first_name: "Karyawan", last_name: "Contoh", phone: "081200000000", whatsapp: null };

beforeEach(() => {
  vi.useFakeTimers({ shouldAdvanceTime: true });
  vi.setSystemTime(new Date("2026-12-25T03:00:00Z"));
  mocks.calls.length = 0;
  mocks.updateProfile.mockReset().mockImplementation(async (body) => void mocks.calls.push(["profile", body]));
  mocks.setUsername.mockReset().mockImplementation(async (body) => void mocks.calls.push(["username", body]));
});
afterEach(() => {
  cleanup();
  vi.useRealTimers();
});

describe("AC164: the profile form of the employee app", () => {
  it("holds the username and has one button", () => {
    show(meOf("kac"));
    expect(field(/Username/).value).toBe("kac");
    expect(screen.getAllByRole("button").map((button) => button.textContent)).toEqual(["Simpan"]);
  });

  it("saves the profile with an empty WhatsApp number, and does not touch an unchanged username", async () => {
    show(meOf("kac"));
    type(/Nama Belakang/, "");
    save();
    await waitFor(() => expect(mocks.calls).toEqual([["profile", { ...PROFILE, last_name: null }]]));
    expect(mocks.setUsername).not.toHaveBeenCalled();
  });

  it("saves the profile first and then the changed username", async () => {
    show(meOf("kac"));
    type(/No\. Telepon/, "0813");
    type(/Username/, "kab");
    save();
    await waitFor(() => expect(mocks.calls).toEqual([["profile", { ...PROFILE, phone: "0813" }], ["username", { username: "kab" }]]));
  });

  it("sends only the username when only the username changed, and only once", async () => {
    show(meOf("kac"));
    type(/Username/, "kab");
    save();
    await waitFor(() => expect(mocks.calls).toEqual([["username", { username: "kab" }]]));
    await waitFor(() => expect((screen.getByRole("button") as HTMLButtonElement).disabled).toBe(false));
    save();
    await waitFor(() => expect(mocks.calls).toHaveLength(2));
    expect(mocks.calls[1]).toEqual(["profile", PROFILE]);
  });

  it("does not change the username when the profile save fails", async () => {
    mocks.updateProfile.mockRejectedValue(new ApiClientError(500, "Terjadi kesalahan"));
    show(meOf("kac"));
    type(/Nama Depan/, "Ratna");
    type(/Username/, "kab");
    save();
    await waitFor(() => expect(mocks.updateProfile).toHaveBeenCalledTimes(1));
    await waitFor(() => expect((screen.getByRole("button") as HTMLButtonElement).disabled).toBe(false));
    expect(mocks.setUsername).not.toHaveBeenCalled();
  });

  it("shows a taken username on its field and keeps the typed value", async () => {
    mocks.setUsername.mockRejectedValue(new ApiClientError(409, "Taken", { success: false, code: "USERNAME_TAKEN" }));
    show(meOf("kac"));
    type(/Username/, "kab");
    save();
    expect(await screen.findByText("Username sudah dipakai.")).toBeTruthy();
    expect(field(/Username/).value).toBe("kab");
  });

  it("locks the username until its next change date; the rest still saves", async () => {
    show(meOf("kac", FUTURE));
    expect(field(/Username/).disabled).toBe(true);
    expect(screen.getByText("Username dapat diubah lagi pada 15 Januari 2027.")).toBeTruthy();
    save();
    await waitFor(() => expect(mocks.calls).toEqual([["profile", PROFILE]]));
  });

  it("stops a wrong or removed username in the browser", async () => {
    show(meOf("kac"));
    for (const value of ["ka1", ""]) {
      type(/Username/, value);
      save();
      expect(await screen.findByText("Username tepat 3 huruf kecil, a sampai z.")).toBeTruthy();
    }
    expect(mocks.calls).toEqual([]);
  });

  it("an account without a username still saves its profile", async () => {
    show(meOf(null));
    save();
    await waitFor(() => expect(mocks.calls).toEqual([["profile", PROFILE]]));
  });
});
