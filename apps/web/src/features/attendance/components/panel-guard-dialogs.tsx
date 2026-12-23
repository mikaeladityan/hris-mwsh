import { ConfirmDialog } from "@/components/ui/dialog/dialog.confirm";
import type { PanelGuard } from "@/hooks/use-panel-guard";
import { CloseUncertainDialog } from "@/features/settings/components/uncertain-outcome";

/**
 * The four questions of the panel guard (DS-O05, DS-M07), with the standard wording of `docs/DESIGN.md`: "Buang perubahan?"
 * with "Buang" and "Batal" for unsaved changes, and "Tutup tanpa memastikan status?" while a save has no answer. Mount it
 * inside the panel body, next to the `usePanelGuard` call, so the router blocker ends with the panel.
 */
export function PanelGuardDialogs({ guard }: { guard: PanelGuard }) {
  return (
    <>
      <DiscardDialog state={guard.discard} />
      <DiscardDialog state={guard.leave} />
      <CloseUncertainDialog open={guard.hold.open} onOpenChange={guard.hold.onOpenChange} onClose={guard.hold.onConfirm} />
      <CloseUncertainDialog open={guard.leaveHold.open} onOpenChange={guard.leaveHold.onOpenChange} onClose={guard.leaveHold.onConfirm} />
    </>
  );
}

function DiscardDialog({ state }: { state: { open: boolean; onOpenChange: (open: boolean) => void; onConfirm: () => void } }) {
  return (
    <ConfirmDialog
      open={state.open}
      onOpenChange={state.onOpenChange}
      title="Buang perubahan?"
      description="Perubahan yang belum disimpan akan hilang."
      confirmLabel="Buang"
      onConfirm={state.onConfirm}
    />
  );
}
