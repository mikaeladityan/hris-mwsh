import type { MutableRefObject } from "react";
import { zodResolver } from "@hookform/resolvers/zod";
import { useForm } from "react-hook-form";
import { RequestSettingsCompanyCreateSchema } from "@hris/shared/settings/master-data.schema";
import { InputForm } from "@/components/ui/form/input";
import type { ResponseSettingsCompanyDTO } from "@/lib/contract-types";
import { useFormMasterData } from "../use.master-data";
import { MasterDataPanelFrame } from "./master-data-panel-frame";

const FormSchema = RequestSettingsCompanyCreateSchema.omit({ idempotency_key: true });
type Values = { code: string; legal_name: string };

interface Props {
    /** The row to edit; none means create. */
    row?: ResponseSettingsCompanyDTO;
    onClose: () => void;
    requestClose: MutableRefObject<() => void>;
}

/** Company panel: `code` and `legal_name`. The code is fixed after create (BR30). The panel mounts per open, so each open gets a new idempotency key. */
export function CompanyForm({ row, onClose, requestClose }: Props) {
    const { createCompany, updateCompany } = useFormMasterData();
    const form = useForm<Values>({
        resolver: zodResolver(FormSchema),
        defaultValues: { code: row?.code ?? "", legal_name: row?.legal_name ?? "" },
    });
    const { errors } = form.formState;
    const send = (values: Values) =>
        row ? updateCompany.mutateAsync({ id: row.id, body: { legal_name: values.legal_name } }) : createCompany.mutateAsync(values);

    return (
        <MasterDataPanelFrame
            title={row ? "Ubah Perusahaan" : "Tambah Perusahaan"}
            description={row ? row.code : "Perusahaan baru"}
            form={form}
            codeField="code"
            pending={createCompany.isPending || updateCompany.isPending}
            submitLabel={row ? "Simpan" : "Tambah"}
            send={send}
            onClose={onClose}
            requestClose={requestClose}
        >
            <InputForm name="code" control={form.control} label="Kode" required maxLength={20} autoComplete="off" disabled={Boolean(row)} error={errors.code} />
            <InputForm name="legal_name" control={form.control} label="Nama" required maxLength={200} autoComplete="off" error={errors.legal_name} />
        </MasterDataPanelFrame>
    );
}
