import { AccountStateLine } from "@/components/account-link";
import { Skeleton } from "@/components/ui/skeleton";
import type { ResponseUserListItemDTO } from "@/lib/contract-types";
import { useUserDetail } from "@/features/user/use.user";

/**
 * The state line of an account with no employee (UA-AC6, AA-BR18). It reads the detail, so a later visit still shows
 * the date. An employee account shows nothing here: the employee screen owns its state (UA-BR3). A failed read shows
 * nothing too; the row actions read the state again on their own.
 */
export function UserAccountState({ user }: { user: Pick<ResponseUserListItemDTO, "id" | "employee_id"> }) {
    const detail = useUserDetail(user.id);
    if (user.employee_id) return null;
    if (detail.isError) return null;
    if (!detail.data) return <Skeleton className="h-4 w-40" />;
    return (
        <div className="flex flex-col gap-0.5">
            <span className="text-[10px] font-extrabold uppercase text-muted-foreground">Status Akun</span>
            <AccountStateLine
                activated_at={detail.data.activated_at}
                link_state={detail.data.link_state}
                link_expires_at={detail.data.link_expires_at}
            />
        </div>
    );
}
