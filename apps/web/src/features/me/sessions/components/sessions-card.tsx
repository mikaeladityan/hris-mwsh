import { useState } from "react";
import { useAtomValue } from "jotai";
import { MonitorSmartphone } from "lucide-react";
import { Alert, AlertDescription } from "@/components/ui/alert";
import { Button } from "@/components/ui/button";
import { Card, CardContent, CardHeader } from "@/components/ui/card";
import { Skeleton } from "@/components/ui/skeleton";
import { isActAsAtom } from "@/features/auth/auth.store";
import { devicesHeaderText, orderSessions } from "../sessions.format";
import { useMeSessions } from "../use.sessions";
import { EndSessionsDialog, type EndTarget } from "./end-sessions-dialog";
import { SessionRow } from "./session-row";

/**
 * The card "Perangkat Aktif" of `/me` (ui.md). The person sees where the account is signed in and ends one session or all other
 * sessions. Under an act-as session the card is not rendered and the list is not read: the API answers 403 `ACT_AS_BLOCKED` (SP-BR22).
 */
export function SessionsCard() {
  const isActAs = useAtomValue(isActAsAtom);
  const query = useMeSessions(!isActAs);
  const [target, setTarget] = useState<EndTarget | null>(null);
  if (isActAs) return null;

  const sessions = query.data ? orderSessions(query.data.items) : [];
  const others = sessions.filter((session) => !session.current);
  const now = new Date();

  return (
    <Card className="gap-0 rounded-md border-border py-0 shadow-none">
      <CardHeader className="flex flex-row items-center justify-between gap-3 py-5">
        <div className="flex items-center gap-3">
          <div className="rounded-md bg-primary/10 p-2.5">
            <MonitorSmartphone aria-hidden="true" className="h-5 w-5 text-primary" />
          </div>
          <div>
            <h2 className="text-base font-bold leading-none text-foreground">Perangkat Aktif</h2>
            {query.data && <p className="text-[11px] text-muted-foreground">{devicesHeaderText(sessions.length)}</p>}
          </div>
        </div>
        {others.length > 0 && (
          <Button type="button" variant="outline" size="sm" className="min-h-11 md:min-h-8" onClick={() => setTarget({ kind: "others", count: others.length })}>
            Akhiri Semua Sesi Lain
          </Button>
        )}
      </CardHeader>
      <CardContent className="pb-5">
        {query.isLoading && (
          <div className="flex flex-col gap-3">
            <Skeleton className="h-10 w-full" />
            <Skeleton className="h-10 w-full" />
            <Skeleton className="h-10 w-full" />
          </div>
        )}
        {query.isError && (
          <Alert variant="destructive">
            <AlertDescription className="flex flex-col items-start gap-3 sm:flex-row sm:items-center sm:justify-between">
              <span>Daftar perangkat belum bisa dimuat.</span>
              <Button type="button" variant="outline" size="sm" onClick={() => void query.refetch()}>
                Coba Lagi
              </Button>
            </AlertDescription>
          </Alert>
        )}
        {query.data && (
          <>
            <ul className="divide-y divide-border">
              {sessions.map((session) => (
                <SessionRow key={session.id} session={session} now={now} onEnd={(row) => setTarget({ kind: "one", session: row })} />
              ))}
            </ul>
            {others.length === 0 && <p className="pt-3 text-sm text-muted-foreground">Tidak ada perangkat lain yang masuk.</p>}
          </>
        )}
      </CardContent>
      {target && query.data && (
        <EndSessionsDialog target={target} stepUpValidUntil={query.data.step_up_valid_until} onClose={() => setTarget(null)} />
      )}
    </Card>
  );
}
