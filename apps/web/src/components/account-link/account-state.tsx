import { StatusPill } from "@/components/ui/status-pill";
import type { EmployeeAccountStateDTO } from "@/lib/contract-types";
import { cn } from "@/lib/utils";
import { accountStateLines, type AccountStateFacts } from "./account-link.format";

/** The badge text of the list column (AA-AC28). It holds no date and does not name the purpose. */
export const ACCOUNT_STATE_LABELS: Record<EmployeeAccountStateDTO, string> = {
  NOT_ACTIVATED: "Belum diaktivasi",
  LINK_LIVE: "Tautan berlaku",
  LINK_EXPIRED: "Tautan kedaluwarsa",
  ACTIVATED: "Aktif",
};

const ACCOUNT_STATE_TONES: Record<EmployeeAccountStateDTO, string> = {
  NOT_ACTIVATED: "border-border bg-muted text-muted-foreground",
  LINK_LIVE: "border-info/25 bg-info/10 text-info",
  LINK_EXPIRED: "border-warning/25 bg-warning/10 text-warning",
  ACTIVATED: "border-success/25 bg-success/10 text-success",
};

/** Text carries the state, not only the color (DS-A05). */
export function AccountStateBadge({ state, className }: { state: EmployeeAccountStateDTO; className?: string }) {
  return <StatusPill className={cn(ACCOUNT_STATE_TONES[state], className)}>{ACCOUNT_STATE_LABELS[state]}</StatusPill>;
}

/** The state line of the detail (AA-BR18): one line, or two for an activated account with a live or expired link. */
export function AccountStateLine({ className, ...facts }: AccountStateFacts & { className?: string }) {
  const lines = accountStateLines(facts);
  return (
    <div className={cn("flex flex-col gap-0.5 text-sm", className)}>
      {lines.map((line) => (
        <span key={line}>{line}</span>
      ))}
    </div>
  );
}
