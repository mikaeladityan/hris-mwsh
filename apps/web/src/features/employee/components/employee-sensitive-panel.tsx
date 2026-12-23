import { Can } from "@/components/auth/can";
import { Button } from "@/components/ui/button";
import type { ResponseEmployeeDTO, ResponseEmployeeSensitiveDTO } from "@/lib/contract-types";
import { PERMISSIONS } from "@/shared/permissions";
import { Fact } from "./employee-fact";

const EMPTY = "—";

/**
 * The NIK and the two addresses of the group "Data Pribadi" (employee/ui.md; BR44). The NIK shows masked until the
 * reveal returns values; the addresses show only after the reveal. Facts only: the group owns the reveal state.
 */
export function SensitiveFacts({ employee, values }: { employee: ResponseEmployeeDTO; values: ResponseEmployeeSensitiveDTO | undefined }) {
    return (
        <>
            <Fact label="NIK" value={values ? (values.nik ?? EMPTY) : (employee.nik_masked ?? EMPTY)} />
            {values && (
                <>
                    <Fact label="Alamat KTP" value={values.address_id_card ?? EMPTY} />
                    <Fact label="Alamat Domisili" value={values.address_residential ?? EMPTY} />
                </>
            )}
        </>
    );
}

/** "Tampilkan Data Sensitif": a secondary button for a holder of `employee:sensitive:read`. The API stays the authority. */
export function RevealSensitiveButton({ pending, onReveal }: { pending: boolean; onReveal: () => void }) {
    return (
        <Can perm={PERMISSIONS.employee.sensitiveRead}>
            <Button type="button" variant="outline" disabled={pending} onClick={onReveal}>
                Tampilkan Data Sensitif
            </Button>
        </Can>
    );
}
