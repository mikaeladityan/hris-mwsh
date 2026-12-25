import { useEffect, useState } from "react";
import { useSetAtom } from "jotai";
import type { AccountLinkIssued } from "@/lib/account-link";
import { errorAtom } from "@/shared/store";
import { AccountLinkDialog, type AccountLinkStateRead } from "./account-link-dialog";
import type { AccountLinkSubject } from "./account-link.messages";
import { AccountLinkReplaceConfirm, AccountLinkVoidConfirm } from "./confirms";

const LOAD_FAILED = "Status tautan tidak dapat dimuat. Coba lagi.";
const STATE_CHANGED = "Tautan sudah berubah. Periksa status terbaru.";

/** Run `load` once per open of a flow and hand the answer to `onRead`. A failed read shows a toast and closes the flow. */
function useStateRead(open: boolean, load: () => Promise<AccountLinkStateRead>, onRead: (state: AccountLinkStateRead) => void, onClose: () => void) {
  const setError = useSetAtom(errorAtom);
  useEffect(() => {
    if (!open) return;
    let cancelled = false;
    load().then(
      (state) => {
        if (!cancelled) onRead(state);
      },
      () => {
        if (cancelled) return;
        setError({ message: LOAD_FAILED });
        onClose();
      },
    );
    return () => {
      cancelled = true;
    };
    // eslint-disable-next-line react-hooks/exhaustive-deps -- the read runs once per open
  }, [open]);
}

type IssueStage = { kind: "loading" } | { kind: "confirm"; linkId: string; expiresAt: string } | { kind: "dialog"; replaceLinkId?: string };

export type AccountLinkIssueFlowProps = {
  open: boolean;
  onClose: () => void;
  subject: string;
  greetingName: string;
  noun: AccountLinkSubject;
  issue: (replaceLinkId?: string) => Promise<AccountLinkIssued>;
  /** A fresh read of the account state (`link_state`, `link_id`, `link_expires_at`). */
  loadState: () => Promise<AccountLinkStateRead>;
};

/**
 * "Buat Tautan" from a button or a row menu (AA-AC36, UA-AC8). It reads the state first. A live link shows the confirm
 * "Buat tautan baru?" with its expiry, and only the click on the confirm sends that `link_id` as `replace_link_id`.
 * Without a live link the dialog "Tautan Akun" opens and sends no id.
 */
export function AccountLinkIssueFlow({ open, onClose, loadState, ...dialog }: AccountLinkIssueFlowProps) {
  const [stage, setStage] = useState<IssueStage>({ kind: "loading" });

  useEffect(() => {
    if (!open) setStage({ kind: "loading" });
  }, [open]);

  useStateRead(
    open,
    loadState,
    (state) =>
      setStage(
        state.link_state === "LIVE" && state.link_id && state.link_expires_at
          ? { kind: "confirm", linkId: state.link_id, expiresAt: state.link_expires_at }
          : { kind: "dialog" },
      ),
    onClose,
  );

  if (!open) return null;
  if (stage.kind === "confirm") {
    return (
      <AccountLinkReplaceConfirm open expiresAt={stage.expiresAt} onConfirm={() => setStage({ kind: "dialog", replaceLinkId: stage.linkId })} onCancel={onClose} />
    );
  }
  if (stage.kind === "dialog") {
    return (
      <AccountLinkDialog
        open
        onOpenChange={(next) => !next && onClose()}
        replaceLinkId={stage.replaceLinkId}
        loadState={loadState}
        {...dialog}
      />
    );
  }
  return null;
}

export type AccountLinkVoidFlowProps = {
  open: boolean;
  onClose: () => void;
  loadState: () => Promise<AccountLinkStateRead>;
  onVoid: (linkId: string) => Promise<unknown>;
  /** The caller reloads the state that its screen shows after a conflict. */
  onStateChanged?: () => void;
};

/**
 * "Batalkan Tautan" (AA-AC8, AA-AC39). It reads the state first and voids the `link_id` that the confirm showed, so a
 * link that another person made in between stays live. A read with no live link closes the flow with a message.
 */
export function AccountLinkVoidFlow({ open, onClose, loadState, onVoid, onStateChanged }: AccountLinkVoidFlowProps) {
  const setError = useSetAtom(errorAtom);
  const [linkId, setLinkId] = useState<string | null>(null);

  useEffect(() => {
    if (!open) setLinkId(null);
  }, [open]);

  useStateRead(
    open,
    loadState,
    (state) => {
      if (state.link_state === "LIVE" && state.link_id) return setLinkId(state.link_id);
      setError({ message: STATE_CHANGED });
      onStateChanged?.();
      onClose();
    },
    onClose,
  );

  if (!open || !linkId) return null;
  return (
    <AccountLinkVoidConfirm
      open
      onOpenChange={(next) => !next && onClose()}
      linkId={linkId}
      onVoid={onVoid}
      onStateChanged={onStateChanged}
    />
  );
}
