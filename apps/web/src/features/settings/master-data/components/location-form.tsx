import { useMemo, useState, type MutableRefObject } from "react";
import { zodResolver } from "@hookform/resolvers/zod";
import { useForm } from "react-hook-form";
import { RequestSettingsLocationCreateSchema } from "@hris/shared/settings/master-data.schema";
import { InputForm } from "@/components/ui/form/input";
import { type Option, SelectForm } from "@/components/ui/form/select";
import type { ResponseSettingsLocationDTO } from "@/lib/contract-types";
import { useDebounce } from "@/shared/hooks";
import { useLookupCompanies, useLookupReferenceItems } from "@/features/settings/lookup/use.lookup";
import { SETTINGS_PICKER_TAKE } from "@/features/settings/settings-keys";
import { useFormMasterData, type MasterDataCommand, type MasterDataSlot } from "../use.master-data";
import { timeZoneOptions } from "../time-zones";
import { MasterDataPanelFrame } from "./master-data-panel-frame";

const FormSchema = RequestSettingsLocationCreateSchema.omit({ idempotency_key: true });
type Values = { company_id: string; code: string; name: string; location_type_id: string; time_zone: string };

interface Props {
    /** The row to edit; none means create. The company and the code stay fixed on edit (BR29, BR30). */
    row?: ResponseSettingsLocationDTO;
    /** The attempt slot of the panel that stays mounted (FS12). */
    slot: MasterDataSlot;
    onClose: () => void;
    requestClose: MutableRefObject<() => void>;
}

/** Picks the rows of a lookup feed as options, and keeps the current value visible before its page loads. */
function lookupOptions(
    pages: { items: { id: string; code: string; name: string }[] }[] | undefined,
    current?: { id: string; name: string },
): Option[] {
    const loaded = (pages ?? []).flatMap((page) => page.items.map((item) => ({ value: item.id, label: item.name, description: item.code })));
    if (current && !loaded.some((option) => option.value === current.id)) loaded.unshift({ value: current.id, label: current.name, description: "" });
    return loaded;
}

/** The form values of the attempt that waits for its outcome (a reopened panel shows them again). */
function attemptValues(command: MasterDataCommand | undefined, row: ResponseSettingsLocationDTO | undefined): Values | undefined {
    if (command?.op === "location-create") return command.body;
    if (command?.op === "location-update" && row) {
        return {
            company_id: row.company.id,
            code: row.code,
            name: command.body.name ?? row.name,
            location_type_id: command.body.location_type_id ?? row.location_type.id,
            time_zone: command.body.time_zone ?? row.time_zone,
        };
    }
    return undefined;
}

/** Location panel: company, code, name, type, and time zone (`ui.md` → Master data panel). */
export function LocationForm({ row, slot, onClose, requestClose }: Props) {
    const write = useFormMasterData(slot, `locations:${row?.id ?? "new"}`);
    const [companySearch, setCompanySearch] = useState("");
    const term = useDebounce(companySearch.trim(), 300);
    const companies = useLookupCompanies(term ? { search: term } : {});
    const types = useLookupReferenceItems("location_type", {});
    const zones = useMemo(timeZoneOptions, []);

    const form = useForm<Values>({
        resolver: zodResolver(FormSchema),
        defaultValues: attemptValues(write.attempt?.payload, row) ?? {
            company_id: row?.company.id ?? "",
            code: row?.code ?? "",
            name: row?.name ?? "",
            location_type_id: row?.location_type.id ?? "",
            time_zone: row?.time_zone ?? "",
        },
    });
    const { errors } = form.formState;
    const toCommand = (values: Values): MasterDataCommand =>
        row
            ? { op: "location-update", id: row.id, body: { name: values.name, location_type_id: values.location_type_id, time_zone: values.time_zone } }
            : { op: "location-create", body: values };

    return (
        <MasterDataPanelFrame
            title={row ? "Ubah Lokasi" : "Tambah Lokasi"}
            description={row ? row.code : "Lokasi baru"}
            form={form}
            codeField="code"
            write={write}
            toCommand={toCommand}
            submitLabel={row ? "Simpan" : "Tambah"}
            onClose={onClose}
            requestClose={requestClose}
        >
            <SelectForm
                name="company_id"
                control={form.control}
                label="Perusahaan"
                required
                canSearching
                placeholder="Pilih perusahaan"
                disabled={Boolean(row)}
                options={lookupOptions(companies.data?.pages, row?.company)}
                isLoading={companies.isLoading}
                error={errors.company_id}
                onSearchChange={setCompanySearch}
                description={companies.hasNextPage ? `Hanya ${SETTINGS_PICKER_TAKE} pertama yang tampil. Ketik untuk mempersempit.` : undefined}
            />
            <InputForm name="code" control={form.control} label="Kode" required maxLength={20} autoComplete="off" disabled={Boolean(row)} error={errors.code} />
            <InputForm name="name" control={form.control} label="Nama" required maxLength={200} autoComplete="off" error={errors.name} />
            <SelectForm
                name="location_type_id"
                control={form.control}
                label="Tipe Lokasi"
                required
                placeholder="Pilih tipe lokasi"
                options={lookupOptions(types.data?.pages, row?.location_type)}
                isLoading={types.isLoading}
                error={errors.location_type_id}
            />
            <SelectForm
                name="time_zone"
                control={form.control}
                label="Zona Waktu"
                required
                canSearching
                placeholder="Pilih zona waktu"
                options={zones}
                error={errors.time_zone}
            />
        </MasterDataPanelFrame>
    );
}
