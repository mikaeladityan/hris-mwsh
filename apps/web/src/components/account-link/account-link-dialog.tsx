import { useEffect, useRef, useState } from "react";
import { useSetAtom } from "jotai";
import { Loader2 } from "lucide-react";
import { Alert, AlertDescription } from "@/components/ui/alert";
import { Button } from "@/components/ui/button";
import { Dialog, DialogContent, DialogDescription, DialogFooter, DialogHeader, DialogTitle } from "@/components/ui/dialog";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import type { AccountLinkIssued } from "@/lib/account-link";
import type { AccountLinkStateDTO } from "@/lib/contract-types";
import { notificationAtom } from "@/shared/store";
import { formatLinkDateTime } from "./account-link.format";
import { accountLinkErrorMessage, isLostAnswer, isStateChanged, type AccountLinkSubject } from "./account-link.messages";
import { AccountLinkReplaceConfirm } from "./confirms";
import { AccountLinkWhatsAppButton } from "./whatsapp-button";

/** The link facts of a fresh read of the employee or user detail. The caller maps its detail to this shape. */
export type AccountLinkStateRead = {
  link_state: AccountLinkStateDTO;
  link_id: string | null;
  link_expires_at: string | null;
};

type Stage =
  | { kind: "busy" }
  | { kind: "shown"; issued: AccountLinkIssued }
  | { kind: "error"; message: string; retry?: () => void }
  | { kind: "lost" }
  | { kind: "confirm"; linkId: string; expiresAt: string };

export type AccountLinkDialogProps = {
  open: boolean;
  onOpenChange: (open: boolean) => void;
  /** The line under the warning, for example "MDL202612220042 · Budi Santoso", or the account email. */
  subject: string;
  /** The name in the WhatsApp message: the nickname or the first name. */
  greetingName: string;
  /** "Karyawan" for an employee account, "Akun" for an account with no employee. */
  noun: AccountLinkSubject;
  /** The `link_id` of a live link that the user saw and confirmed to replace. Absent for a first link. */
  replaceLinkId?: string;
  /** One call to the issue route. It must not retry. The dialog sends `replace_link_id` only from a confirmed state. */
  issue: (replaceLinkId?: string) => Promise<AccountLinkIssued>;
  /** A fresh read of the account state. Used after a lost answer and after a state conflict. */
  loadState: () => Promise<AccountLinkStateRead>;
};

/**
 * Dialog "Tautan Akun" (auth/ui.md → AA Elements). It opens busy, makes the link, and shows it once. The link lives only
 * in the state of this component: it is no query, no atom, and no URL, and it is gone when the dialog closes (AA-AC2).
 * A lost answer cannot be replayed, so "Buat Tautan Baru" reads the state first and sends nothing until the confirm
 * is clicked (AA-AC36).
 */
export function AccountLinkDialog({
  open,
  onOpenChange,
  subject,
  greetingName,
  noun,
  replaceLinkId,
  issue,
  loadState,
}: AccountLinkDialogProps) {
  const setNotification = useSetAtom(notificationAtom);
  const [stage, setStage] = useState<Stage>({ kind: "busy" });
  const started = useRef(false);
  const attempt = useRef(0);
  const mounted = useRef(false);

  // The effect sets the flag again after the StrictMode test unmount, so a real unmount is the only false value.
  useEffect(() => {
    mounted.current = true;
    return () => {
      mounted.current = false;
    };
  }, []);

  const issueWith = async (id: string | undefined): Promise<void> => {
    const mine = ++attempt.current;
    const current = () => attempt.current === mine;
    setStage({ kind: "busy" });
    try {
      const issued = await issue(id);
      if (current()) setStage({ kind: "shown", issued });
    } catch (error) {
      if (!current()) return;
      if (isStateChanged(error)) return void reload();
      if (isLostAnswer(error)) return setStage({ kind: "lost" });
      const retryable = error instanceof Error && "status" in error && (error.status === 429 || error.status === 503);
      setStage({ kind: "error", message: accountLinkErrorMessage(error, noun), ...(retryable ? { retry: () => void issueWith(id) } : {}) });
    }
  };

  const reload = async (): Promise<void> => {
    const mine = ++attempt.current;
    setStage({ kind: "busy" });
    try {
      const state = await loadState();
      // A page change unmounts the dialog without `open=false`: no POST may follow, or its link would never show (AA-AC36).
      if (attempt.current !== mine || !mounted.current) return;
      if (state.link_state === "LIVE" && state.link_id && state.link_expires_at) {
        setStage({ kind: "confirm", linkId: state.link_id, expiresAt: state.link_expires_at });
      } else {
        await issueWith(undefined);
      }
    } catch {
      if (attempt.current !== mine) return;
      setStage({ kind: "error", message: "Status tautan tidak dapat dimuat. Coba lagi.", retry: () => void reload() });
    }
  };

  // The opening call. The ref stops a second call of the same open (StrictMode runs an effect twice): a second issue
  // would make a second link and hide the first.
  useEffect(() => {
    if (!open) {
      started.current = false;
      attempt.current += 1;
      setStage({ kind: "busy" });
      return;
    }
    if (started.current) return;
    started.current = true;
    void issueWith(replaceLinkId);
    // eslint-disable-next-line react-hooks/exhaustive-deps -- the call runs once per open
  }, [open]);

  const copy = async (link: string) => {
    try {
      await navigator.clipboard.writeText(link);
      setNotification({ title: "Salin Tautan", message: "Tautan disalin" });
    } catch {
      // The clipboard is blocked: the field stays selectable by hand.
    }
  };

  const handleOpenChange = (next: boolean) => {
    if (!next && stage.kind === "busy") return;
    onOpenChange(next);
  };

  const confirming = stage.kind === "confirm";
  const title = stage.kind === "shown" ? (stage.issued.purpose === "ACTIVATE" ? "Tautan Aktivasi" : "Tautan Reset Kata Sandi") : "Tautan Akun";

  return (
    <>
      <Dialog open={open && !confirming} onOpenChange={handleOpenChange}>
        <DialogContent className="sm:max-w-lg" onInteractOutside={(event) => stage.kind === "busy" && event.preventDefault()}>
          <DialogHeader>
            <DialogTitle>{title}</DialogTitle>
            <DialogDescription className="sr-only">Tautan untuk mengatur kata sandi akun.</DialogDescription>
          </DialogHeader>

          {stage.kind === "busy" && (
            <div role="status" className="flex items-center gap-2 py-6 text-sm text-muted-foreground">
              <Loader2 className="size-4 animate-spin" aria-hidden />
              <span>Membuat tautan...</span>
            </div>
          )}

          {stage.kind === "shown" && (
            <div className="flex flex-col gap-4">
              <Alert variant="warning">
                <AlertDescription>
                  Tautan ini hanya tampil sekarang. Setelah dialog ditutup, buat tautan baru untuk melihatnya lagi.
                </AlertDescription>
              </Alert>
              <p className="text-sm">
                {noun}: <span className="font-medium">{subject}</span>
              </p>
              <div className="flex flex-col gap-1.5">
                <Label htmlFor="account-link-field">Tautan</Label>
                <div className="flex flex-col gap-2 sm:flex-row">
                  <Input
                    id="account-link-field"
                    readOnly
                    value={stage.issued.link}
                    onFocus={(event) => event.currentTarget.select()}
                    className="font-mono text-xs"
                  />
                  <Button size="sm" className="font-bold sm:self-center" onClick={() => void copy(stage.issued.link)}>
                    Salin Tautan
                  </Button>
                </div>
              </div>
              <p className="text-xs text-muted-foreground">Berlaku sampai {formatLinkDateTime(stage.issued.expires_at)}</p>
              <div>
                <AccountLinkWhatsAppButton issued={stage.issued} name={greetingName} />
              </div>
            </div>
          )}

          {stage.kind === "lost" && (
            <Alert variant="warning">
              <AlertDescription>Tautan mungkin sudah dibuat, tetapi tidak terbaca.</AlertDescription>
            </Alert>
          )}

          {stage.kind === "error" && (
            <Alert variant="destructive">
              <AlertDescription>{stage.message}</AlertDescription>
            </Alert>
          )}

          <DialogFooter>
            {stage.kind === "lost" && (
              <Button size="sm" className="font-bold" onClick={() => void reload()}>
                Buat Tautan Baru
              </Button>
            )}
            {stage.kind === "error" && stage.retry && (
              <Button size="sm" className="font-bold" onClick={stage.retry}>
                Coba Lagi
              </Button>
            )}
            <Button variant="outline" size="sm" onClick={() => handleOpenChange(false)} disabled={stage.kind === "busy"}>
              Tutup
            </Button>
          </DialogFooter>
        </DialogContent>
      </Dialog>

      {stage.kind === "confirm" && (
        <AccountLinkReplaceConfirm
          open={open}
          expiresAt={stage.expiresAt}
          onConfirm={() => void issueWith(stage.linkId)}
          onCancel={() => onOpenChange(false)}
        />
      )}
    </>
  );
}
