// @vitest-environment jsdom
import { render, screen } from "@testing-library/react";
import { describe, expect, it } from "vitest";
import { EnvironmentBadge } from "@/components/layout/environment-badge";
import { resolveAppEnv } from "@/lib/app-env";

// Risk: the badge must show only on staging. Production and local dev must never render it.
describe("EnvironmentBadge", () => {
    it("renders the Staging badge for staging", () => {
        render(<EnvironmentBadge env={resolveAppEnv({ VITE_APP_ENV: "staging" })} />);
        expect(screen.getByText("Staging").getAttribute("data-env")).toBe("staging");
    });

    it("renders nothing in development", () => {
        const { container } = render(
            <EnvironmentBadge env={resolveAppEnv({ VITE_APP_ENV: "development" })} />,
        );
        expect(container.firstChild).toBeNull();
    });

    it("renders nothing in production", () => {
        const { container } = render(
            <EnvironmentBadge env={resolveAppEnv({ VITE_APP_ENV: "production" })} />,
        );
        expect(container.firstChild).toBeNull();
    });
});
