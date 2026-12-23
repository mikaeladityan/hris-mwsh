import { Button } from "@/components/ui/button";
import type { ResponseAnnouncementVersionSummaryDTO } from "@/lib/contract-types";
import { formatWib } from "@/lib/utils";
import { AnnouncementStatusBadge } from "./announcement-status-badge";

interface Props {
  versions: readonly ResponseAnnouncementVersionSummaryDTO[];
  /** The number of the version that the page shows. */
  shown: number;
  onSelect: (number: number) => void;
}

/** "Riwayat Versi": one row per version; a row selects the version that the page shows (announcement/ui.md, AC5). */
export function VersionHistory({ versions, shown, onSelect }: Props) {
  return (
    <section aria-labelledby="version-history-title" className="space-y-2">
      <h2 id="version-history-title" className="text-sm font-semibold">Riwayat Versi</h2>
      <ul className="divide-y divide-border rounded-md border border-border">
        {[...versions]
          .sort((a, b) => b.number - a.number)
          .map((version) => (
            <li key={version.id} className="flex flex-wrap items-center justify-between gap-2 px-3 py-2">
              <div className="flex items-center gap-3">
                <Button
                  type="button"
                  variant="link"
                  className="h-auto p-0 tabular-nums"
                  aria-current={version.number === shown ? "true" : undefined}
                  onClick={() => onSelect(version.number)}
                >
                  {`v${version.number}`}
                </Button>
                <AnnouncementStatusBadge status={version.status} />
              </div>
              <span className="text-xs text-muted-foreground">
                {version.published_at ? `Terbit ${formatWib(version.published_at)}` : "Belum terbit"}
              </span>
            </li>
          ))}
      </ul>
    </section>
  );
}
