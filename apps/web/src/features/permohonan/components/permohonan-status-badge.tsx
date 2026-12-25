import { StatusPill } from "@/components/ui/status-pill";
import type { PermohonanStatusDTO } from "@/lib/contract-types";
import { STATUS_CLASSES, STATUS_LABELS } from "../permohonan.labels";

/** The status chip. The text carries the meaning; the colour never stands alone (DS-A05). */
export function PermohonanStatusBadge({ status }: { status: PermohonanStatusDTO }) {
    return <StatusPill className={STATUS_CLASSES[status]}>{STATUS_LABELS[status]}</StatusPill>;
}
