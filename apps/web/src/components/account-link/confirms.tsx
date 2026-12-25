import { useState } from "react";
import { useSetAtom } from "jotai";
import { Alert, AlertDescription } from "@/components/ui/alert";
import { Button } from "@/components/ui/button";
import { Dialog, DialogContent, DialogDescription, DialogFooter, DialogHeader, DialogTitle } from "@/components/ui/dialog";
import { notificationAtom } from "@/shared/store";
import { formatLinkDate } from "./account-link.format";
import { accountLinkVoidErrorMessage, isLinkNotLive, isLostAnswer, isStateChanged } from "./account-link.messages";

/**
 * Confirm "Buat tautan baru?" (AA-AC36). It shows the expiry of the live link that the caller just read. The caller
 * sends the id of that link as `replace_link_id` only after this click. A close or "Batal" sends nothing.
 */
export function AccountLinkReplaceConfirm({
  open,
  expiresAt,
  onConfirm,
  onCancel,
}: {
  open: boolean;
  expiresAt: string;
  onConfirm: () => void;
  onCancel: () => void;
}) {
  return (
    <Dialog open={open} onOpenChange={(next) => !next && onCancel()}>
      <DialogContent className="sm:max-w-md">
        <DialogHeader>
          <DialogTitle>Buat tautan baru?</DialogTitle>
          <DialogDescription>
            Tautan yang berlaku sekarang berlaku sampai {formatLinkDate(expiresAt)}. Tautan itu akan berhenti berlaku.
          </DialogDescription>
        </DialogHeader>
        <DialogFooter>
          <Button variant="outline" size="sm" onClick={onCancel}>
            Batal
          </Button>
          <Button size="sm" className="font-bold" onClick={onConfirm}>
            Buat Tautan Baru
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  );
}

/**
 * Confirm "Batalkan tautan?" (AA-AC8, AA-AC39). `linkId` is the id of the link on screen when the confirm opened: the
 * void sends it, so a link that another person made in between stays live. 409 `LINK_CHANGED` shows its sentence,
 * keeps the dialog open, and asks the caller to reload the state.
 */
export function AccountLinkVoidConfirm({
  open,
  onOpenChange,
  linkId,
  onVoid,
  onStateChanged,
}: {
  open: boolean;
  onOpenChange: (open: boolean) => void;
  linkId: string;
  onVoid: (linkId: string) => Promise<unknown>;
  onStateChanged?: () => void;
}) {
  const setNotification = useSetAtom(notificationAtom);
  const [pending, setPending] = useState(false);
  const [error, setError] = useState<string | null>(null);
  // After a conflict or a lost answer `linkId` is old: the button stays off until the user closes and opens a new confirm.
  const [stale, setStale] = useState(false);

  const close = (next: boolean) => {
    if (pending) return;
    if (!next) {
      setError(null);
      setStale(false);
    }
    onOpenChange(next);
  };

  const confirm = async () => {
    setPending(true);
    setError(null);
    try {
      await onVoid(linkId);
      setNotification({ title: "Batalkan Tautan", message: "Tautan dibatalkan" });
      onOpenChange(false);
    } catch (failure) {
      setError(accountLinkVoidErrorMessage(failure));
      // A conflict or a lost answer means the page shows an old state: reload it, keep this dialog for the user to read
      // the sentence, and do not offer the same `linkId` again (DS-M07, AA-AC39).
      if (isStateChanged(failure) || isLinkNotLive(failure) || isLostAnswer(failure)) {
        setStale(true);
        onStateChanged?.();
      }
    } finally {
      setPending(false);
    }
  };

  return (
    <Dialog open={open} onOpenChange={close}>
      <DialogContent className="sm:max-w-md">
        <DialogHeader>
          <DialogTitle>Batalkan tautan?</DialogTitle>
          <DialogDescription>Karyawan tidak dapat memakai tautan ini lagi. Kata sandi dan sesi tidak berubah.</DialogDescription>
        </DialogHeader>
        {error && (
          <Alert variant="destructive">
            <AlertDescription>{error}</AlertDescription>
          </Alert>
        )}
        <DialogFooter>
          <Button variant="outline" size="sm" onClick={() => close(false)} disabled={pending}>
            Kembali
          </Button>
          <Button variant="destructive" size="sm" className="font-bold" onClick={() => void confirm()} disabled={pending || stale}>
            {pending ? "Memproses..." : "Batalkan Tautan"}
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  );
}
