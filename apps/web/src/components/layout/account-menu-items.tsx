import { Link } from "@tanstack/react-router";
import { useAtomValue } from "jotai";
import { DropdownMenuGroup, DropdownMenuItem } from "@/components/ui/dropdown-menu";
import { Can } from "@/components/auth/can";
import { hasEmployeeId } from "@/features/auth/auth.landing";
import { currentUserAtom } from "@/features/auth/auth.store";
import { accountMenuFor } from "./account-menu.config";

type AccountMenuItemsProps = {
  /** Called after a link is followed, so the mobile drawer can close itself. */
  onNavigate?: () => void;
};

/**
 * Own-account links of the profile menu (DS-L06: account pages live here, not in the
 * sidebar groups). Shared by the sidebar footer and the topbar avatar menu.
 */
export function AccountMenuItems({ onNavigate }: AccountMenuItemsProps) {
  // The profile pages and the employee items follow the kind of account (BR28, BR30).
  const items = accountMenuFor(hasEmployeeId(useAtomValue(currentUserAtom)));
  return (
    <DropdownMenuGroup>
      {items.map(item => {
        const Icon = item.icon;
        return (
          <Can key={item.url} anyOf={item.perm ? Array.isArray(item.perm) ? item.perm : [item.perm] : undefined}
            allOf={item.allOf ? [...item.allOf] : undefined}>
            <DropdownMenuItem asChild>
              <Link to={item.url} onClick={onNavigate}>
                {Icon && <Icon />}
                <span>{item.title}</span>
              </Link>
            </DropdownMenuItem>
          </Can>
        );
      })}
    </DropdownMenuGroup>
  );
}
