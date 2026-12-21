import { UserCheck } from "lucide-react";
import { Alert, AlertDescription } from "@/components/ui/alert";
import { Button } from "@/components/ui/button";
import { formatActAsTime } from "../act-as-format";
import { useActAsLifecycle, useActAsSession } from "../use.act-as-session";

/**
 * App shell banner during act-as (ui.md → Banner). It stays on every screen and cannot be closed.
 * It also mounts the session lifecycle: resume after a reload, end at `expires_at`, notice after an end.
 */
export function ActAsBanner() {
    useActAsLifecycle();
    const { session, end } = useActAsSession();
    if (!session) return null;

    return (
        <Alert className="rounded-none border-x-0 border-t-0 border-warning/25 bg-warning/10 text-foreground">
            <UserCheck className="text-warning" aria-hidden />
            <AlertDescription className="flex flex-wrap items-center justify-between gap-2 text-foreground">
                <span>
                    Anda bekerja sebagai <strong>{session.target.name}</strong> ({session.target.email}) · berakhir{" "}
                    {formatActAsTime(session.expires_at)}
                </span>
                <Button size="sm" onClick={() => void end()}>
                    Kembali ke akun saya
                </Button>
            </AlertDescription>
        </Alert>
    );
}
