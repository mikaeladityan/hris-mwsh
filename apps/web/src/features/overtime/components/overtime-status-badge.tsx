import { StatusPill } from "@/components/ui/status-pill";
import type { OvertimeOrderStatusDTO } from "@/lib/contract-types";
import { ORDER_STATUS_CLASSES, ORDER_STATUS_LABELS } from "../overtime.labels";

/** The status chip of an order. The text carries the meaning; the colour never stands alone (DS-A05). */
export function OvertimeStatusBadge({ status }: { status: OvertimeOrderStatusDTO }) {
    return <StatusPill className={ORDER_STATUS_CLASSES[status]}>{ORDER_STATUS_LABELS[status]}</StatusPill>;
}
