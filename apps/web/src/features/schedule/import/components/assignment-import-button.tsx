import { useNavigate } from "@tanstack/react-router";
import { Upload } from "lucide-react";
import { Can } from "@/components/auth/can";
import { Button } from "@/components/ui/button";
import { PERMISSIONS } from "@/shared/permissions";

/**
 * The secondary entry `Impor CSV` on `/schedule/assignments` (schedule/ui.md → Impor Penetapan, DS-B01: the primary action
 * stays `Tambah Penetapan`). `<Can>` is UX only; the route guard and the API `RequirePerm` stay the authority.
 */
export function AssignmentImportButton() {
    const navigate = useNavigate();
    return (
        <Can perm={PERMISSIONS.schedule.manage}>
            <Button type="button" variant="outline" onClick={() => void navigate({ to: "/schedule/assignments/import" })}>
                <Upload aria-hidden className="size-4" /> Impor CSV
            </Button>
        </Can>
    );
}
