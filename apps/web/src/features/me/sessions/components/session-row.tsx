import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import type { ResponseMeSessionDTO } from "@/lib/contract-types";
import { endsOnLongText, endsOnText, lastUsedText } from "../sessions.format";

type Props = {
  session: ResponseMeSessionDTO;
  now: Date;
  /** Opens the confirm dialog of this session. The current row has no action: the person leaves it with "Keluar". */
  onEnd: (session: ResponseMeSessionDTO) => void;
};

/**
 * One session of the card "Perangkat Aktif" (ui.md → Card). A list item, not a table row: the device label comes first for a
 * screen reader. It shows the IP as the API sends it, never a user agent or a token. Secondary text may wrap.
 */
export function SessionRow({ session, now, onEnd }: Props) {
  const place = session.last_ip ?? session.ip;
  return (
    <li className="flex flex-col gap-2 py-3 md:flex-row md:items-center md:justify-between md:gap-4">
      <div className="flex min-w-0 flex-col gap-1 md:flex-row md:items-center md:gap-6">
        <div className="flex flex-wrap items-center gap-2">
          <span className="text-sm font-semibold text-foreground">{session.device_label}</span>
          {session.current && <Badge variant="default">Perangkat ini</Badge>}
        </div>
        {place && <span className="font-mono text-xs text-muted-foreground">{place}</span>}
        <span className="text-xs text-muted-foreground">Terakhir dipakai {lastUsedText(session.last_seen_at, now)}</span>
        <span className="text-xs text-muted-foreground">
          Berakhir <span aria-hidden="true">{endsOnText(session.expires_at)}</span>
          <span className="sr-only">{endsOnLongText(session.expires_at)}</span>
        </span>
      </div>
      {!session.current && (
        <Button type="button" variant="outline" size="sm" className="min-h-11 md:min-h-8" onClick={() => onEnd(session)}>
          Akhiri Sesi
        </Button>
      )}
    </li>
  );
}
