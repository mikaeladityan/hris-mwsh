import { Link, createFileRoute } from "@tanstack/react-router";

// Route shell (T33). Authenticated-only: the shell guard of `(application)/route.tsx` is the only guard (BR23).
// T37 replaces the component with the form of `employee/ui.md`.
export const Route = createFileRoute("/(application)/change-password/")({
    component: ChangePasswordShell,
});

function ChangePasswordShell() {
    return (
        <section>
            <h1>Ganti Kata Sandi</h1>
            <Link to="/">Beranda</Link>
        </section>
    );
}
