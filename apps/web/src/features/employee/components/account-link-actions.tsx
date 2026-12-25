import { useState } from "react";
import { useAtomValue } from "jotai";
import { Can } from "@/components/auth/can";
import { AccountLinkIssueFlow, AccountLinkVoidFlow } from "@/components/account-link";
import { Button } from "@/components/ui/button";
import { currentUserAtom, isActAsAtom } from "@/features/auth/auth.store";
import type { ResponseEmployeeDTO } from "@/lib/contract-types";
import { PERMISSIONS } from "@/shared/permissions";
import { useAccountLinkStateLoader, useActionAccountLinkIssue, useActionAccountLinkVoid } from "../use.employee";

// INACTIVE and CANCELLED are final: the record is read-only (BR7).
const FINAL_STATUSES = ["INACTIVE", "CANCELLED"];

/**
 * True when HR may make a link for this account: it exists, it is not the own account, the employee is not final, and
 * the account is not suspended (AA-BR10, AA-AC15). The API stays the authority.
 */
export const canIssueAccountLink = (employee: ResponseEmployeeDTO, ownAccountId: string | undefined): boolean =>
    employee.account !== null &&
    employee.account.id !== ownAccountId &&
    !FINAL_STATUSES.includes(employee.status) &&
    employee.account.status !== "SUSPENDED";

/** "Buat Tautan" and "Batalkan Tautan" in the group "Akun" (employee/ui.md → EA Elements; secondary buttons, DS-B01). */
export function AccountLinkActions({ employee }: { employee: ResponseEmployeeDTO }) {
    const me = useAtomValue(currentUserAtom);
    const actAs = useAtomValue(isActAsAtom);
    const [issueOpen, setIssueOpen] = useState(false);
    const [voidOpen, setVoidOpen] = useState(false);
    const issueAction = useActionAccountLinkIssue(employee.id);
    const voidAction = useActionAccountLinkVoid(employee.id);
    const loadState = useAccountLinkStateLoader(employee.id);

    const account = employee.account;
    // An act-as session never makes or voids a link (AA-BR10).
    if (!account || actAs || account.id === me?.id) return null;
    const canIssue = canIssueAccountLink(employee, me?.id);
    const canVoid = account.link_state === "LIVE" && !FINAL_STATUSES.includes(employee.status);
    if (!canIssue && !canVoid) return null;

    return (
        <Can perm={PERMISSIONS.employee.manage}>
            {canIssue && (
                <Button type="button" variant="outline" onClick={() => setIssueOpen(true)}>
                    Buat Tautan
                </Button>
            )}
            {canVoid && (
                <Button type="button" variant="outline" onClick={() => setVoidOpen(true)}>
                    Batalkan Tautan
                </Button>
            )}
            <AccountLinkIssueFlow
                open={issueOpen}
                onClose={() => setIssueOpen(false)}
                subject={`${employee.employee_number} · ${employee.full_name}`}
                greetingName={employee.preferred_name ?? employee.full_name.split(" ")[0]}
                noun="Karyawan"
                issue={(replaceLinkId) => issueAction.mutateAsync(replaceLinkId ? { replace_link_id: replaceLinkId } : {})}
                loadState={loadState}
            />
            <AccountLinkVoidFlow
                open={voidOpen}
                onClose={() => setVoidOpen(false)}
                loadState={loadState}
                onVoid={(linkId) => voidAction.mutateAsync({ link_id: linkId })}
            />
        </Can>
    );
}
