import { useForm, type Resolver } from "react-hook-form";
import { zodResolver } from "@hookform/resolvers/zod";
import { Button } from "@/components/ui/button";
import { CheckboxForm } from "@/components/ui/form/checkbox";
import { Form } from "@/components/ui/form/main";
import { InputForm } from "@/components/ui/form/input";
import { SelectForm } from "@/components/ui/form/select";
import { Sheet, SheetContent, SheetDescription, SheetFooter, SheetHeader, SheetTitle } from "@/components/ui/sheet";
import type { ResponseContractTypeDTO } from "@/lib/contract-types";
import { ApiClientError } from "@/lib/api-error";
import { handleApiFormError } from "@/lib/utils/error";
import {
    RequestContractTypeCreateSchema,
    toRequestContractTypeCreate,
    toRequestContractTypeUpdate,
    type RequestContractTypeCreateFormValues,
} from "@hris/shared/organization/contract-type.schema";
import { useFormContractType } from "../use.organization";
import { CATEGORY_LABELS } from "./contract-type-columns";

type Values = Omit<RequestContractTypeCreateFormValues, "default_months"> & { default_months: number | null; active: boolean };

const CATEGORY_OPTIONS = Object.entries(CATEGORY_LABELS).map(([value, label]) => ({ value, label }));

/** The fields of the shared schema. An empty months box is `null` in the form; the schema reads it as no value. */
const schemaInput = (values: Values) => ({ name: values.name, category: values.category, default_months: values.default_months ?? undefined });

// The schema has no `active` and would drop it from the result: the edit flag goes back in.
const resolver: Resolver<Values> = async (values, context, options) => {
    const schemaResolver = zodResolver(RequestContractTypeCreateSchema) as unknown as Resolver<ReturnType<typeof schemaInput>>;
    const result = await schemaResolver(schemaInput(values), context, options as unknown as Parameters<typeof schemaResolver>[2]);
    return Object.keys(result.errors).length > 0
        ? ({ values: {}, errors: result.errors } as Awaited<ReturnType<Resolver<Values>>>)
        : ({ values: { ...values, ...result.values, default_months: result.values.default_months ?? null }, errors: {} } as Awaited<ReturnType<Resolver<Values>>>);
};

/** What changed from the stored row. A PATCH body has at least one field (BR16). */
function changes(values: Values, row: ResponseContractTypeDTO) {
    const next = { name: values.name, category: values.category, default_months: values.default_months ?? null, active: values.active };
    return {
        ...(next.name !== row.name ? { name: next.name } : {}),
        ...(next.category !== row.category ? { category: next.category } : {}),
        ...(next.default_months !== row.default_months ? { default_months: next.default_months } : {}),
        ...(next.active !== row.active ? { active: next.active } : {}),
    };
}

type Props = {
    /** `"new"` opens the create panel; a row opens the edit panel; `null` keeps the panel closed. */
    target: ResponseContractTypeDTO | "new" | null;
    onClose: () => void;
};

/**
 * Side panel of `Jenis Kontrak` (organization/ui.md; DS-F04): create and edit. The write has no idempotency key
 * (organization/ui.md → Forms). A 409 shows on a field: a duplicate name on the name, a category change of a used
 * type on the category (O-AC22). Edit sends only what changed.
 */
export function ContractTypePanel({ target, onClose }: Props) {
    return (
        <Sheet open={target !== null} onOpenChange={(open) => !open && onClose()}>
            <SheetContent className="w-full gap-0 p-0 sm:max-w-md">
                {target !== null && <ContractTypePanelBody key={target === "new" ? "new" : target.id} row={target === "new" ? undefined : target} onClose={onClose} />}
            </SheetContent>
        </Sheet>
    );
}

function ContractTypePanelBody({ row, onClose }: { row?: ResponseContractTypeDTO; onClose: () => void }) {
    const { create, update } = useFormContractType();
    const form = useForm<Values>({
        resolver,
        defaultValues: { name: row?.name ?? "", category: row?.category ?? ("" as Values["category"]), default_months: row?.default_months ?? null, active: row?.active ?? true },
    });
    const errors = form.formState.errors;
    const saving = create.isPending || update.isPending;

    const onSubmit = form.handleSubmit(async (values) => {
        try {
            if (!row) {
                await create.mutateAsync(toRequestContractTypeCreate(RequestContractTypeCreateSchema.parse(schemaInput(values))));
            } else {
                const body = changes(values, row);
                if (Object.keys(body).length === 0) return onClose();
                await update.mutateAsync({ id: row.id, body: toRequestContractTypeUpdate(body) });
            }
            onClose();
        } catch (error) {
            if (handleApiFormError(error, form.setError)) return;
            // A duplicate name, or a category change of a type that a contract uses (O-AC22).
            if (error instanceof ApiClientError && error.status === 409) {
                form.setError(row && values.category !== row.category ? "category" : "name", { type: "server", message: error.message });
            }
        }
    });

    return (
        <Form methods={form} onSubmit={onSubmit} noValidate className="flex min-h-0 flex-1 flex-col">
            <SheetHeader className="border-b border-border p-4 pr-12">
                <SheetTitle className="text-base font-bold text-foreground">{row ? "Ubah Jenis Kontrak" : "Tambah Jenis Kontrak"}</SheetTitle>
                <SheetDescription>{row ? row.name : "Jenis kontrak baru"}</SheetDescription>
            </SheetHeader>
            <div className="flex flex-1 flex-col gap-4 overflow-y-auto p-4">
                <InputForm name="name" control={form.control} label="Nama" required maxLength={100} autoComplete="off" error={errors.name} />
                <SelectForm control={form.control} name="category" label="Kategori" placeholder="Pilih kategori" options={CATEGORY_OPTIONS} required error={errors.category} />
                <InputForm name="default_months" control={form.control} label="Lama Default (bulan)" type="number" min={1} max={1200} blankNumberValue={null} error={errors.default_months} />
                {row && <CheckboxForm control={form.control} name="active" label="Aktif" />}
            </div>
            <SheetFooter className="flex-row justify-end gap-2 border-t border-border p-4">
                <Button type="button" variant="outline" onClick={onClose} disabled={saving}>
                    Batal
                </Button>
                <Button type="submit" disabled={saving}>
                    {saving ? "Menyimpan..." : "Simpan"}
                </Button>
            </SheetFooter>
        </Form>
    );
}
