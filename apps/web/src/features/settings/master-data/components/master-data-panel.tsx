import { useRef } from "react";
import { Sheet, SheetContent } from "@/components/ui/sheet";
import type { ResponseSettingsCompanyDTO, ResponseSettingsLocationDTO, ResponseSettingsReferenceItemDTO } from "@/lib/contract-types";
import type { ReferenceMasterDataList } from "@/features/settings/settings-access";
import { MASTER_DATA_CONFIG } from "../master-data.labels";
import { useMasterDataSlot, type MasterDataSlot } from "../use.master-data";
import { CompanyForm } from "./company-form";
import { LocationForm } from "./location-form";
import { ReferenceItemForm } from "./reference-item-form";

/** What the panel edits: no `row` means create. */
export type PanelTarget =
    | { list: "companies"; row?: ResponseSettingsCompanyDTO }
    | { list: "locations"; row?: ResponseSettingsLocationDTO }
    | { list: ReferenceMasterDataList; row?: ResponseSettingsReferenceItemDTO };

interface Props {
    /** `null` closes the panel. */
    target: PanelTarget | null;
    onClose: () => void;
}

/** Side panel of the master data lists (`ui.md` → Master data panel, DS-F04: at most 6 fields, one group). The form mounts per open. */
export function MasterDataPanel({ target, onClose }: Props) {
    // The form owns the dirty state (DS-O05): the X button and the overlay ask it before they close.
    const requestClose = useRef<() => void>(onClose);
    // The attempt lives here: this component stays mounted while the sheet closes (FS12).
    const slot = useMasterDataSlot();
    return (
        <Sheet open={target !== null} onOpenChange={(next) => (next ? undefined : requestClose.current())}>
            <SheetContent className="w-full gap-0 p-0 sm:max-w-lg">
                {target && <PanelBody target={target} slot={slot} onClose={onClose} requestClose={requestClose} />}
            </SheetContent>
        </Sheet>
    );
}

interface BodyProps {
    target: PanelTarget;
    slot: MasterDataSlot;
    onClose: () => void;
    requestClose: React.MutableRefObject<() => void>;
}

function PanelBody({ target, slot, onClose, requestClose }: BodyProps) {
    if (target.list === "companies") return <CompanyForm row={target.row} slot={slot} onClose={onClose} requestClose={requestClose} />;
    if (target.list === "locations") return <LocationForm row={target.row} slot={slot} onClose={onClose} requestClose={requestClose} />;
    const { kind } = MASTER_DATA_CONFIG[target.list];
    return kind ? <ReferenceItemForm kind={kind} list={target.list} row={target.row} slot={slot} onClose={onClose} requestClose={requestClose} /> : null;
}
