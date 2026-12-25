import { AccountLinkIssueFlow, AccountLinkVoidFlow } from "@/components/account-link";
import type { ResponseUserListItemDTO } from "@/lib/contract-types";
import { useAccountLinkStateLoader, useActionAccountLinkIssue, useActionAccountLinkVoid } from "@/features/user/use.user";

type Props = { user: ResponseUserListItemDTO; onClose: () => void };

/** The first name for the greeting of the WhatsApp message (AA-AC18). */
const greetingOf = (user: ResponseUserListItemDTO): string => user.profile.first_name;

/**
 * Row action "Buat Tautan Akun" of an account with no employee (user/ui.md → UA Elements). The row has no `link_id`, so
 * the flow reads the detail first and shows the replace confirm when a link is live (UA-AC8).
 */
export function UserAccessLinkIssue({ user, onClose }: Props) {
    const issue = useActionAccountLinkIssue(user.id);
    const loadState = useAccountLinkStateLoader(user.id);
    return (
        <AccountLinkIssueFlow
            open
            onClose={onClose}
            subject={user.email ?? user.profile.first_name}
            greetingName={greetingOf(user)}
            noun="Akun"
            issue={(replaceLinkId) => issue.mutateAsync(replaceLinkId ? { replace_link_id: replaceLinkId } : {})}
            loadState={loadState}
        />
    );
}

/** Row action "Batalkan Tautan": reads the detail, shows the confirm with that link, and voids that `link_id` (UA-AC8). */
export function UserAccessLinkVoid({ user, onClose }: Props) {
    const voidLink = useActionAccountLinkVoid(user.id);
    const loadState = useAccountLinkStateLoader(user.id);
    return <AccountLinkVoidFlow open onClose={onClose} loadState={loadState} onVoid={(linkId) => voidLink.mutateAsync({ link_id: linkId })} />;
}
