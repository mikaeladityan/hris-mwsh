import { Link } from "@tanstack/react-router";
import { useAtomValue } from "jotai";
import { Building2, ChevronRight, Loader2, Lock, LogOut, MapPin, ShieldCheck } from "lucide-react";
import { InstallAppItem } from "@/components/employee-shell/install-app-item";
import { Button } from "@/components/ui/button";
import { Card, CardContent } from "@/components/ui/card";
import { usePageTitle } from "@/components/providers/page-title";
import { hasBackofficeDestination } from "@/features/auth/auth.landing";
import { actAsCanStartAtom, currentUserAtom } from "@/features/auth/auth.store";
import { useActionAuth } from "@/features/auth/use.auth";
import { MeProfilePage } from "./index";

const rowClass = "h-12 w-full justify-start gap-3 rounded-none px-4 text-sm font-medium";

/**
 * "Akun" (`/me`) of the employee shell (ADR 0039 §6, §7, BR27, BR28): the links of the account, then the profile components
 * (profile, photo, signature, password). The backoffice `/account` page renders the same `MeProfilePage` (BR30).
 * "Pemberitahuan Privasi" belongs to `privacy-notice`, which adds its own row with its own route.
 */
export function AccountHubPage() {
    usePageTitle("Akun");
    const user = useAtomValue(currentUserAtom);
    const canStartActAs = useAtomValue(actAsCanStartAtom) === true;
    const { logout } = useActionAuth();
    // Buka Backoffice only when the account has a backoffice destination (BR28). UX only: the API RequirePerm decides.
    const showBackoffice = user !== null && hasBackofficeDestination(user, { canStartActAs });

    return (
        <div className="flex w-full flex-col gap-4">
            <Card className="gap-0 overflow-hidden rounded-md border-border py-0 shadow-none">
                <CardContent className="divide-y divide-border p-0">
                    <Button asChild variant="ghost" className={rowClass}>
                        <Link to="/me/address">
                            <MapPin aria-hidden="true" className="size-4 text-primary" />
                            <span className="flex-1 text-left">Alamat</span>
                            <ChevronRight aria-hidden="true" className="size-4 text-muted-foreground" />
                        </Link>
                    </Button>
                    <Button asChild variant="ghost" className={rowClass}>
                        <Link to="/me/change-password">
                            <Lock aria-hidden="true" className="size-4 text-primary" />
                            <span className="flex-1 text-left">Ubah Password</span>
                            <ChevronRight aria-hidden="true" className="size-4 text-muted-foreground" />
                        </Link>
                    </Button>
                    <Button asChild variant="ghost" className={rowClass}>
                        <Link to="/me/privacy-notice">
                            <ShieldCheck aria-hidden="true" className="size-4 text-primary" />
                            <span className="flex-1 text-left">Pemberitahuan Privasi</span>
                            <ChevronRight aria-hidden="true" className="size-4 text-muted-foreground" />
                        </Link>
                    </Button>
                    <InstallAppItem rowClass={rowClass} />
                    {showBackoffice && (
                        <Button asChild variant="ghost" className={rowClass}>
                            <Link to="/">
                                <Building2 aria-hidden="true" className="size-4 text-primary" />
                                <span className="flex-1 text-left">Buka Backoffice</span>
                                <ChevronRight aria-hidden="true" className="size-4 text-muted-foreground" />
                            </Link>
                        </Button>
                    )}
                    <Button
                        type="button"
                        variant="ghost"
                        className={`${rowClass} text-destructive hover:text-destructive`}
                        disabled={logout.isPending}
                        onClick={() => logout.mutate()}
                    >
                        {logout.isPending ? (
                            <Loader2 aria-hidden="true" className="size-4 animate-spin" />
                        ) : (
                            <LogOut aria-hidden="true" className="size-4" />
                        )}
                        <span>{logout.isPending ? "Keluar..." : "Keluar"}</span>
                    </Button>
                </CardContent>
            </Card>
            <MeProfilePage compact />
        </div>
    );
}
