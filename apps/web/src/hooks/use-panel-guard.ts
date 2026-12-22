import { useRef, useState } from "react";
import { useBlocker } from "@tanstack/react-router";

export interface PanelGuardOptions {
  /** True when the panel holds changes that a close or a navigation would drop. */
  dirty: boolean;
  /**
   * True while the panel holds a save whose outcome is unknown or still running (DS-M07, FS12). A close or a
   * navigation then asks the uncertain-outcome question (`hold`, `leaveHold`), never the "Buang" question.
   */
  hold?: boolean;
  /** Closes the panel. It runs at once when nothing changed, or after the user confirms a question. */
  onClose: () => void;
}

/**
 * The unsaved-changes guard of one side panel (DS-O05). It covers the close ("Batal", Esc, outside
 * click) and in-app navigation or a tab close. Mount it inside the panel so the router blocker ends with it.
 */
export function usePanelGuard({ dirty, hold = false, onClose }: PanelGuardOptions) {
  const [askDiscard, setAskDiscard] = useState(false);
  const [askHold, setAskHold] = useState(false);
  const dirtyRef = useRef(dirty);
  dirtyRef.current = dirty;
  const holdRef = useRef(hold);
  holdRef.current = hold;
  // Our own save or the user's "Buang" lifts the blocker for the next navigation only.
  const allowRef = useRef(false);

  const blocker = useBlocker({
    shouldBlockFn: () => (dirtyRef.current || holdRef.current) && !allowRef.current,
    enableBeforeUnload: () => (dirtyRef.current || holdRef.current) && !allowRef.current,
    withResolver: true,
  });
  const blocked = blocker.status === "blocked";

  function requestClose() {
    if (holdRef.current) {
      setAskHold(true);
      return;
    }
    if (dirtyRef.current) {
      setAskDiscard(true);
      return;
    }
    onClose();
  }

  function discardAndClose() {
    allowRef.current = true;
    setAskDiscard(false);
    onClose();
  }

  function holdAndClose() {
    allowRef.current = true;
    setAskHold(false);
    onClose();
  }

  function leavePage() {
    allowRef.current = true;
    blocker.proceed?.();
  }

  const resetBlocker = (open: boolean) => {
    if (!open) blocker.reset?.();
  };

  return {
    requestClose,
    /** Call before a save navigates away, so the guard does not ask again. */
    allowLeave: () => { allowRef.current = true; },
    discard: {
      open: askDiscard,
      onOpenChange: setAskDiscard,
      onConfirm: discardAndClose,
    },
    /** The "Buang" question of a navigation. It never shows while the panel holds an uncertain save. */
    leave: {
      open: blocked && !hold,
      onOpenChange: resetBlocker,
      onConfirm: leavePage,
    },
    /** The uncertain-outcome question of a close. */
    hold: {
      open: askHold,
      onOpenChange: setAskHold,
      onConfirm: holdAndClose,
    },
    /** The uncertain-outcome question of a navigation. */
    leaveHold: {
      open: blocked && hold,
      onOpenChange: resetBlocker,
      onConfirm: leavePage,
    },
  };
}

export type PanelGuard = ReturnType<typeof usePanelGuard>;
