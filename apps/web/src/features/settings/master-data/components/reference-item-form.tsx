import type { MutableRefObject } from "react";
import { zodResolver } from "@hookform/resolvers/zod";
import { useForm } from "react-hook-form";
import { RequestSettingsReferenceItemCreateSchema } from "@hris/shared/settings/master-data.schema";
import { InputForm } from "@/components/ui/form/input";
import type { ResponseSettingsReferenceItemDTO } from "@/lib/contract-types";
import { referenceObject } from "../master-data.labels";
import { useFormMasterData, type MasterDataCommand, type MasterDataSlot } from "../use.master-data";
import { MasterDataPanelFrame } from "./master-data-panel-frame";

const FormSchema = RequestSettingsReferenceItemCreateSchema.omit({ idempotency_key: true });
type Values = { code: string; name: string; sort_order: number };

interface Props {
    kind: string;
    /** The row to edit; none means create. */
    row?: ResponseSettingsReferenceItemDTO;
    /** The attempt slot of the panel that stays mounted (FS12). */
    slot: MasterDataSlot;
    /** The list that opened the panel (`location-types` or `employee-types`): part of the attempt target. */
    list: string;
    onClose: () => void;
    requestClose: MutableRefObject<() => void>;
}

/** The form values of the attempt that waits for its outcome (a reopened panel shows them again). */
function attemptValues(command: MasterDataCommand | undefined, row: ResponseSettingsReferenceItemDTO | undefined): Values | undefined {
    if (command?.op === "item-create") return { code: command.body.code, name: command.body.name, sort_order: command.body.sort_order };
    if (command?.op === "item-update" && row) {
        return { code: row.code, name: command.body.name ?? row.name, sort_order: command.body.sort_order ?? row.sort_order };
    }
    return undefined;
}

/** Reference list item panel: `code`, `name`, `sort_order`. The code is fixed after create (BR30). */
export function ReferenceItemForm({ kind, list, row, slot, onClose, requestClose }: Props) {
    const write = useFormMasterData(slot, `${list}:${row?.id ?? "new"}`);
    const object = referenceObject(kind);
    const form = useForm<Values>({
        resolver: zodResolver(FormSchema),
        defaultValues: attemptValues(write.attempt?.payload, row) ?? { code: row?.code ?? "", name: row?.name ?? "", sort_order: row?.sort_order ?? 0 },
    });
    const { errors } = form.formState;
    const toCommand = (values: Values): MasterDataCommand =>
        row
            ? { op: "item-update", kind, id: row.id, body: { name: values.name, sort_order: values.sort_order } }
            : { op: "item-create", kind, body: values };

    return (
        <MasterDataPanelFrame
            title={row ? `Ubah ${object}` : `Tambah ${object}`}
            description={row ? row.code : `${object} baru`}
            form={form}
            codeField="code"
            write={write}
            toCommand={toCommand}
            submitLabel={row ? "Simpan" : "Tambah"}
            onClose={onClose}
            requestClose={requestClose}
        >
            <InputForm name="code" control={form.control} label="Kode" required maxLength={20} autoComplete="off" disabled={Boolean(row)} error={errors.code} />
            <InputForm name="name" control={form.control} label="Nama" required maxLength={200} autoComplete="off" error={errors.name} />
            <InputForm name="sort_order" control={form.control} label="Urutan" required type="number" min={0} max={9999} error={errors.sort_order} />
        </MasterDataPanelFrame>
    );
}
