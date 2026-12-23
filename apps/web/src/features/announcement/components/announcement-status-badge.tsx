import { StatusPill } from "@/components/ui/status-pill";
import type { AnnouncementVersionStatus } from "@/lib/contract-types";
import { ANNOUNCEMENT_STATUS_LABELS, ANNOUNCEMENT_STATUS_STYLES } from "../announcement.labels";

/** The status of a version as a pill. The label carries the meaning; the color only supports it (DS-A05). */
export function AnnouncementStatusBadge({ status }: { status: AnnouncementVersionStatus }) {
  return <StatusPill className={ANNOUNCEMENT_STATUS_STYLES[status]}>{ANNOUNCEMENT_STATUS_LABELS[status]}</StatusPill>;
}
