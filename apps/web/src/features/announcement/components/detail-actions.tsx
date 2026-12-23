import { useState } from "react";
import { Link, useNavigate } from "@tanstack/react-router";
import { Can } from "@/components/auth/can";
import { Button } from "@/components/ui/button";
import { ConfirmDialog } from "@/components/ui/dialog/dialog.confirm";
import type { ResponseAnnouncementDTO, ResponseAnnouncementVersionDTO } from "@/lib/contract-types";
import { PERMISSIONS } from "@/shared/permissions";
import { useActionAnnouncement } from "../use.announcement-form";

interface Props {
  detail: ResponseAnnouncementDTO;
  /** The version that the page shows. The actions apply to it. */
  version: ResponseAnnouncementVersionDTO;
  onPublish: () => void;
  onExpire: () => void;
  onArchive: () => void;
}

/**
 * The header actions of the detail (announcement/ui.md, DS-B01). The state of the shown version sets the actions:
 * a DRAFT has one primary action, a SUPERSEDED or ARCHIVED version has none. Hiding is UX only: the API checks each key (FS01).
 */
export function DetailActions({ detail, version, onPublish, onExpire, onArchive }: Props) {
  const navigate = useNavigate();
  const actions = useActionAnnouncement();
  const [confirmDelete, setConfirmDelete] = useState(false);
  const target = { id: detail.id, number: version.number };

  const createCorrection = async () => {
    try {
      const created = await actions.createCorrection.mutateAsync(detail.id);
      await navigate({ to: "/announcement/$id/edit", params: { id: detail.id }, search: { version: created.number } });
    } catch {
      // The hook shows the error.
    }
  };

  const cancelSchedule = async () => {
    try {
      await actions.cancelSchedule.mutateAsync(target);
    } catch {
      // The hook shows the error.
    }
  };

  const deleteDraft = async () => {
    await actions.deleteVersion.mutateAsync(target);
    // The first version is the announcement itself: with no version left, the page has nothing to show.
    if (version.number === 1) await navigate({ to: "/announcement" });
  };

  switch (version.status) {
    case "DRAFT":
      return (
        <div className="flex flex-wrap gap-2">
          <Can perm={PERMISSIONS.announcement.manage}>
            <Button asChild variant="outline">
              <Link to="/announcement/$id/edit" params={{ id: detail.id }} search={{ version: version.number }}>Ubah</Link>
            </Button>
            <Button type="button" variant="outline" onClick={() => setConfirmDelete(true)}>
              Hapus Draf
            </Button>
            <ConfirmDialog
              open={confirmDelete}
              onOpenChange={setConfirmDelete}
              title="Hapus Draf?"
              description="Draf ini dihapus dan tidak dapat dikembalikan."
              confirmLabel="Hapus Draf"
              variant="destructive"
              isPending={actions.deleteVersion.isPending}
              onConfirm={deleteDraft}
            />
          </Can>
          <Can perm={PERMISSIONS.announcement.publish}>
            <Button type="button" onClick={onPublish}>Terbitkan</Button>
          </Can>
        </div>
      );
    case "PUBLISHED":
      return (
        <div className="flex flex-wrap gap-2">
          {detail.open_version === null ? (
            <Can perm={PERMISSIONS.announcement.manage}>
              <Button type="button" variant="outline" disabled={actions.createCorrection.isPending} onClick={() => void createCorrection()}>
                Buat Koreksi
              </Button>
            </Can>
          ) : null}
          <Can perm={PERMISSIONS.announcement.publish}>
            <Button type="button" variant="outline" onClick={onExpire}>Akhiri Sekarang</Button>
          </Can>
        </div>
      );
    case "EXPIRED":
      return (
        <Can perm={PERMISSIONS.announcement.publish}>
          <Button type="button" variant="outline" onClick={onArchive}>Arsipkan</Button>
        </Can>
      );
    case "SCHEDULED":
      return (
        <Can perm={PERMISSIONS.announcement.publish}>
          <Button type="button" variant="outline" disabled={actions.cancelSchedule.isPending} onClick={() => void cancelSchedule()}>
            Batalkan Jadwal
          </Button>
        </Can>
      );
    default:
      return null;
  }
}
