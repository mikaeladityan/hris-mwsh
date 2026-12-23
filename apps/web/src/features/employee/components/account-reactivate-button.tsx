import { Can } from "@/components/auth/can";
import { Button } from "@/components/ui/button";
import type { ResponseEmployeeDTO } from "@/lib/contract-types";
import { PERMISSIONS } from "@/shared/permissions";
import { useActionEmployeeAccount } from "../use.employee-form";

/** True when HR can enable the account again: the deadline locked it and the employee is ACTIVE (BR39). */
export const canReactivateAccount = (employee: ResponseEmployeeDTO): boolean =>
    employee.status === "ACTIVE" && employee.account?.locked_for_default_password === true;

/** "Aktifkan Kembali Akun" in the group Akun (employee/ui.md; `employee:manage`). A secondary button, no confirm dialog. */
export function AccountReactivateButton({ employee }: { employee: ResponseEmployeeDTO }) {
    const { reactivate } = useActionEmployeeAccount(employee.id);
    if (!canReactivateAccount(employee)) return null;
    return (
        <Can perm={PERMISSIONS.employee.manage}>
            <Button type="button" variant="outline" disabled={reactivate.isPending} onClick={() => reactivate.mutate()}>
                Aktifkan Kembali Akun
            </Button>
        </Can>
    );
}
