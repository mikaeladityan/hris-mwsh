import type { ReactNode } from "react";
import { Link, type LinkProps } from "@tanstack/react-router";
import { useAtomValue } from "jotai";
import { Building2, Loader2, Lock, LogOut, MapPinHouse, MonitorSmartphone, ShieldCheck, Signature, UserRound, type LucideIcon } from "lucide-react";
import { InstallAppItem } from "@/components/employee-shell/install-app-item";
import { MenuRowContent, menuRowClass } from "@/components/employee-shell/menu-row";
import { UserAvatar } from "@/components/layout/user-avatar";
import { usePageTitle } from "@/components/providers/page-title";
import { Button } from "@/components/ui/button";
import { hasBackofficeDestination } from "@/features/auth/auth.landing";
import { actAsCanStartAtom, currentUserAtom, isActAsAtom } from "@/features/auth/auth.store";
import { displayName, nameInitials } from "@/features/auth/profile-name";
import { useActionAuth } from "@/features/auth/use.auth";
import { useMe } from "../use.me";

const listClass = "divide-y divide-border overflow-hidden rounded-md bg-card shadow-card";

/**
 * "Akun" (`/me`) of the employee shell (schedule BR65, ADR 0039 §6, §7): a menu without a form. Each row opens its own page.
 * The backoffice `/account` page keeps every profile card on one page (BR30).
 */
export function AccountHubPage() {
    usePageTitle("Akun");
    const canStartActAs = useAtomValue(actAsCanStartAtom) === true;
    const isActAs = useAtomValue(isActAsAtom);
    const user = useAtomValue(currentUserAtom);
    const { logout } = useActionAuth();
    // Buka Backoffice only when the account has a backoffice destination (BR28). UX only: the API RequirePerm decides.
    const showBackoffice = user !== null && hasBackofficeDestination(user, { canStartActAs });

    return (
        <div className="attendance-surface flex w-full flex-col gap-5">
            <AccountSummary />
            <MenuGroup title="Data Saya">
                <MenuLink to="/me/profile" icon={UserRound} label="Profil Saya" />
                <MenuLink to="/me/address" icon={MapPinHouse} label="Alamat" />
                <MenuLink to="/me/signature" icon={Signature} label="Tanda Tangan" />
            </MenuGroup>
            <MenuGroup title="Pengaturan">
                <MenuLink to="/me/change-password" icon={Lock} label="Ubah Password" />
                {/* The API refuses the device list during an act-as session (SP-BR22). */}
                {!isActAs && <MenuLink to="/me/devices" icon={MonitorSmartphone} label="Perangkat Aktif" />}
                <MenuLink to="/me/privacy-notice" icon={ShieldCheck} label="Pemberitahuan Privasi" />
                <InstallAppItem />
                {showBackoffice && <MenuLink to="/" icon={Building2} label="Buka Backoffice" />}
            </MenuGroup>
            <div className={listClass}>
                <Button type="button" variant="ghost" className={menuRowClass} disabled={logout.isPending} onClick={() => logout.mutate()}>
                    <MenuRowContent
                        icon={logout.isPending ? Loader2 : LogOut}
                        label={logout.isPending ? "Keluar..." : "Keluar"}
                        tone="danger"
                        pending={logout.isPending}
                    />
                </Button>
            </div>
        </div>
    );
}

function AccountSummary() {
    const user = useAtomValue(currentUserAtom);
    // The profile read is fresh after an edit on `/me/profile`; the session copy of the name is not.
    const name = useMe().data?.profile ?? user?.profile;
    if (!user || !name) return null;
    return (
        <div className="flex items-center gap-4">
            <UserAvatar
                initials={nameInitials(name)}
                className="size-19"
                fallbackClassName="bg-hero text-2xl font-semibold text-hero-foreground"
            />
            <div className="min-w-0 flex-1">
                <h2 className="text-xl leading-tight font-semibold tracking-tight break-words">{displayName(name)}</h2>
                {user.position?.name && <p className="mt-1 text-sm text-muted-foreground">{user.position.name}</p>}
                {user.email && <p className="text-sm break-all text-muted-foreground">{user.email}</p>}
            </div>
        </div>
    );
}

function MenuGroup({ title, children }: { title: string; children: ReactNode }) {
    return (
        <section aria-label={title} className="flex flex-col gap-2.5">
            <h2 className="text-base font-semibold">{title}</h2>
            <div className={listClass}>{children}</div>
        </section>
    );
}

function MenuLink({ to, icon, label }: { to: LinkProps["to"]; icon: LucideIcon; label: string }) {
    return (
        <Button asChild variant="ghost" className={menuRowClass}>
            <Link to={to}>
                <MenuRowContent icon={icon} label={label} />
            </Link>
        </Button>
    );
}
