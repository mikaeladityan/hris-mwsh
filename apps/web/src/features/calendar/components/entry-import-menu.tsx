import { useNavigate } from "@tanstack/react-router";
import { MoreHorizontal } from "lucide-react";
import { Can } from "@/components/auth/can";
import { Button } from "@/components/ui/button";
import { DropdownMenu, DropdownMenuContent, DropdownMenuItem, DropdownMenuTrigger } from "@/components/ui/dropdown-menu";
import { PERMISSIONS } from "@/shared/permissions";

/**
 * The header menu "Lainnya" with "Impor Hari (CSV)" (calendar/ui.md → Where the import starts; DS-G01, C-AC69). It shows only for
 * `calendar:manage`; the route guard and the API stay the authority. On `/calendar/changes/new` the page guard
 * (`usePanelGuard`) blocks the navigation and asks "Buang perubahan?" before the link runs.
 */
export function EntryImportMenu() {
    const navigate = useNavigate();
    return (
        <Can perm={PERMISSIONS.calendar.manage}>
            <DropdownMenu>
                <DropdownMenuTrigger asChild>
                    <Button type="button" variant="outline">
                        <MoreHorizontal aria-hidden className="size-4" /> Lainnya
                    </Button>
                </DropdownMenuTrigger>
                <DropdownMenuContent align="end" className="w-48">
                    <DropdownMenuItem onSelect={() => void navigate({ to: "/calendar/changes/import" })}>Impor Hari (CSV)</DropdownMenuItem>
                </DropdownMenuContent>
            </DropdownMenu>
        </Can>
    );
}
