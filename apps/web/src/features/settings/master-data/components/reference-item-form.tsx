import type { MutableRefObject } from "react";
import { zodResolver } from "@hookform/resolvers/zod";
import { useForm } from "react-hook-form";
import { RequestSettingsReferenceItemCreateSchema } from "@hris/shared/settings/master-data.schema";
import { InputForm } from "@/components/ui/form/input";
import type { ResponseSettingsReferenceItemDTO } from "@/lib/contract-types";
import { referenceObject } from "../master-data.labels";
import { useFormMasterData } from "../use.master-data";
import { MasterDataPanelFrame } from "./master-data-panel-frame";

const FormSchema = RequestSettingsReferenceItemCreateSchema.omit({ idempotency_key: true });
type Values = { code: string; name: string; sort_order: number };

interface Props {
    kind: string;
    /** The row to edit; none means create. */
    row?: ResponseSettingsReferenceItemDTO;
    onClose: () => void;
    requestClose: MutableRefObject<() => void>;
}

/** Reference list item panel: `code`, `name`, `sort_order`. The code is fixed after create (BR30). */
export function ReferenceItemForm({ kind, row, onClose, requestClose }: Props) {
    const { createItem, updateItem } = useFormMasterData();
    const object = referenceObject(kind);
    const form = useForm<Values>({
        resolver: zodResolver(FormSchema),
        defaultValues: { code: row?.code ?? "", name: row?.name ?? "", sort_order: row?.sort_order ?? 0 },
    });
    const { errors } = form.formState;
    const send = (values: Values) =>
        row
            ? updateItem.mutateAsync({ kind, id: row.id, body: { name: values.name, sort_order: values.sort_order } })
            : createItem.mutateAsync({ kind, body: values });

    return (
        <MasterDataPanelFrame
            title={row ? `Ubah ${object}` : `Tambah ${object}`}
            description={row ? row.code : `${object} baru`}
            form={form}
            codeField="code"
            pending={createItem.isPending || updateItem.isPending}
            submitLabel={row ? "Simpan" : "Tambah"}
            send={send}
            onClose={onClose}
            requestClose={requestClose}
        >
            <InputForm name="code" control={form.control} label="Kode" required maxLength={20} autoComplete="off" disabled={Boolean(row)} error={errors.code} />
            <InputForm name="name" control={form.control} label="Nama" required maxLength={200} autoComplete="off" error={errors.name} />
            <InputForm name="sort_order" control={form.control} label="Urutan" required type="number" min={0} max={9999} error={errors.sort_order} />
        </MasterDataPanelFrame>
    );
}
