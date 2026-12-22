import type { MutableRefObject } from "react";
import { zodResolver } from "@hookform/resolvers/zod";
import { useForm } from "react-hook-form";
import { RequestSettingsCompanyCreateSchema } from "@hris/shared/settings/master-data.schema";
import { InputForm } from "@/components/ui/form/input";
import type { ResponseSettingsCompanyDTO } from "@/lib/contract-types";
import { useFormMasterData, type MasterDataCommand, type MasterDataSlot } from "../use.master-data";
import { MasterDataPanelFrame } from "./master-data-panel-frame";

const FormSchema = RequestSettingsCompanyCreateSchema.omit({ idempotency_key: true });
type Values = { code: string; legal_name: string };

interface Props {
    /** The row to edit; none means create. */
    row?: ResponseSettingsCompanyDTO;
    /** The attempt slot of the panel that stays mounted (FS12). */
    slot: MasterDataSlot;
    onClose: () => void;
    requestClose: MutableRefObject<() => void>;
}

/** The form values of the attempt that waits for its outcome (a reopened panel shows them again). */
function attemptValues(command: MasterDataCommand | undefined, row: ResponseSettingsCompanyDTO | undefined): Values | undefined {
    if (command?.op === "company-create") return { code: command.body.code, legal_name: command.body.legal_name };
    if (command?.op === "company-update") return { code: row?.code ?? "", legal_name: command.body.legal_name ?? row?.legal_name ?? "" };
    return undefined;
}

/** Company panel: `code` and `legal_name`. The code is fixed after create (BR30). The attempt of a lost answer stays in the slot of the panel. */
export function CompanyForm({ row, slot, onClose, requestClose }: Props) {
    const write = useFormMasterData(slot, `companies:${row?.id ?? "new"}`);
    const form = useForm<Values>({
        resolver: zodResolver(FormSchema),
        defaultValues: attemptValues(write.attempt?.payload, row) ?? { code: row?.code ?? "", legal_name: row?.legal_name ?? "" },
    });
    const { errors } = form.formState;
    const toCommand = (values: Values): MasterDataCommand =>
        row ? { op: "company-update", id: row.id, body: { legal_name: values.legal_name } } : { op: "company-create", body: values };

    return (
        <MasterDataPanelFrame
            title={row ? "Ubah Perusahaan" : "Tambah Perusahaan"}
            description={row ? row.code : "Perusahaan baru"}
            form={form}
            codeField="code"
            write={write}
            toCommand={toCommand}
            submitLabel={row ? "Simpan" : "Tambah"}
            onClose={onClose}
            requestClose={requestClose}
        >
            <InputForm name="code" control={form.control} label="Kode" required maxLength={20} autoComplete="off" disabled={Boolean(row)} error={errors.code} />
            <InputForm name="legal_name" control={form.control} label="Nama" required maxLength={200} autoComplete="off" error={errors.legal_name} />
        </MasterDataPanelFrame>
    );
}
