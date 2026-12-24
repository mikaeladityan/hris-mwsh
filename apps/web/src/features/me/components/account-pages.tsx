import { useAtomValue } from "jotai";
import { Skeleton } from "@/components/ui/skeleton";
import { isActAsAtom } from "@/features/auth/auth.store";
import { SessionsCard } from "../sessions/components/sessions-card";
import { SignatureCard } from "../signature/components/signature-card";
import { useMe } from "../use.me";
import { AccountPage } from "./account-page";
import { PhotoCard } from "./photo-card";
import { ProfileCard } from "./profile-card";

/** `/me/profile` (BR65): photo, name, phone, and username. */
export function EmployeeProfilePage() {
    const { data: me } = useMe();
    return (
        <AccountPage title="Profil Saya">
            {me ? (
                <>
                    <PhotoCard me={me} compact />
                    <ProfileCard me={me} />
                </>
            ) : (
                <>
                    <Skeleton className="h-64 w-full rounded-md" />
                    <Skeleton className="h-96 w-full rounded-md" />
                </>
            )}
        </AccountPage>
    );
}

/** `/me/signature` (BR65). The page head has the title, so the header of the card hides. */
export function EmployeeSignaturePage() {
    return (
        <AccountPage title="Tanda Tangan" className="[&_[data-slot=card-header]]:hidden">
            <SignatureCard />
        </AccountPage>
    );
}

/** `/me/devices` (BR65). The card renders nothing during an act-as session, because the API refuses that read (SP-BR22). */
export function EmployeeDevicesPage() {
    const isActAs = useAtomValue(isActAsAtom);
    return (
        // The column is narrow: the button "Akhiri Semua Sesi Lain" goes below the title of the card.
        <AccountPage title="Perangkat Aktif" className="[&_[data-slot=card-header]]:flex-col [&_[data-slot=card-header]]:items-stretch">
            {isActAs ? (
                <p className="py-10 text-center text-sm text-muted-foreground">Daftar perangkat hanya bisa dilihat oleh pemilik akun.</p>
            ) : (
                <SessionsCard />
            )}
        </AccountPage>
    );
}
