import { useAtomValue } from "jotai";
import { Card, CardContent } from "@/components/ui/card";
import { Skeleton } from "@/components/ui/skeleton";
import { isActAsAtom } from "@/features/auth/auth.store";
import { SessionsCard } from "../sessions/components/sessions-card";
import { SignatureCard } from "../signature/components/signature-card";
import { useMe } from "../use.me";
import { AccountPage } from "./account-page";
import { EmployeeProfileForm } from "./employee-profile-form";
import { PhotoCard } from "./photo-card";

/** The page head has the title, so the header of the shared card hides. */
const noCardHeader = "[&_[data-slot=card-header]]:hidden";

/** `/me/profile` (BR65): the photo, then one form for the name, the phone, and the username. The page head has the title. */
export function EmployeeProfilePage() {
    const { data: me } = useMe();
    return (
        <AccountPage title="Profil Saya" className={noCardHeader}>
            {me ? (
                <>
                    <PhotoCard me={me} compact />
                    <Card>
                        <CardContent>
                            <EmployeeProfileForm me={me} />
                        </CardContent>
                    </Card>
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
        <AccountPage title="Tanda Tangan" className={noCardHeader}>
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
