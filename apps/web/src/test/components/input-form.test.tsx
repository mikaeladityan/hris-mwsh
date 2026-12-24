/** @vitest-environment jsdom */
// InputForm links its error message to the field for a screen reader and keeps the hint ids of the caller (AA-AC12).
import { cleanup, render, screen } from "@testing-library/react";
import { useForm } from "react-hook-form";
import { afterEach, describe, expect, it } from "vitest";
import { InputForm } from "@/components/ui/form/input";

function Field({ error, hint }: { error?: string; hint?: string }) {
  const form = useForm({ defaultValues: { password: "" } });
  return (
    <InputForm
      control={form.control}
      name="password"
      label="Kata sandi"
      error={error ? { message: error } : undefined}
      aria-describedby={hint}
    />
  );
}

afterEach(() => cleanup());

describe("InputForm accessibility", () => {
  it("has no invalid state and no description without an error or a hint", () => {
    render(<Field />);
    const input = screen.getByLabelText("Kata sandi");
    expect(input.getAttribute("aria-invalid")).toBeNull();
    expect(input.getAttribute("aria-describedby")).toBeNull();
  });

  it("points to the error message when one shows", () => {
    render(<Field error="Terlalu umum" />);
    const input = screen.getByLabelText("Kata sandi");
    expect(input.getAttribute("aria-invalid")).toBe("true");
    expect(input.getAttribute("aria-describedby")).toBe(screen.getByText("Terlalu umum").id);
  });

  it("keeps the hint id of the caller next to the error id while the error shows", () => {
    render(<Field error="Terlalu umum" hint="password-hint" />);
    const ids = (screen.getByLabelText("Kata sandi").getAttribute("aria-describedby") ?? "").split(" ");
    expect(ids).toEqual(["password-hint", "password-error"]);
  });

  it("keeps only the hint id of the caller when no error shows", () => {
    render(<Field hint="password-hint" />);
    expect(screen.getByLabelText("Kata sandi").getAttribute("aria-describedby")).toBe("password-hint");
  });
});
