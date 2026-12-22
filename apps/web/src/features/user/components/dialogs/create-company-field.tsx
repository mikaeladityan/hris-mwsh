import { useEffect, useMemo, type ComponentProps } from "react";
import { useInfiniteQuery } from "@tanstack/react-query";
import { Button } from "@/components/ui/button";
import { MultiSelectForm } from "@/components/ui/form/multi.select";
import { companyScopeQueries, toCompanyOptions, type CompanyOption } from "@/features/rbac/company/company.queries";
import { feedRows } from "@/features/settings/settings-feed";
import { useSettingsScope } from "@/features/settings/settings-keys";

export const GROUP_HINT = "Kosong berarti akun belum punya perusahaan.";
export const NO_COMPANY_MESSAGE = "Anda belum punya perusahaan. Hubungi administrator grup.";

export type CompanyOptions = {
    options: CompanyOption[];
    /** True until every page of the lookup has arrived. */
    isLoading: boolean;
    isError: boolean;
    /** The lookup loaded and holds no company: the actor has no company in scope. */
    isEmpty: boolean;
    refetch: () => void;
};

/**
 * The companies in scope of the actor (`ui.md` → Create panel). The lookup returns pages of 20; the panel needs the whole
 * list to preselect a single company, so it asks for the next page until none is left.
 */
export function useCompanyOptions(): CompanyOptions {
    const query = useInfiniteQuery(companyScopeQueries.inScope(useSettingsScope()));
    const { hasNextPage, isFetchingNextPage, fetchNextPage } = query;

    useEffect(() => {
        if (hasNextPage && !isFetchingNextPage) void fetchNextPage();
    }, [hasNextPage, isFetchingNextPage, fetchNextPage]);

    const options = useMemo(() => toCompanyOptions(feedRows(query.data).rows), [query.data]);
    const isLoading = query.isLoading || hasNextPage;
    return {
        options,
        isLoading,
        isError: query.isError,
        isEmpty: !isLoading && !query.isError && options.length === 0,
        refetch: () => void query.refetch(),
    };
}

type Props = {
    // The field wrapper types its control loosely (`components/ui/form/*.tsx`); the panel passes its own control.
    control: ComponentProps<typeof MultiSelectForm>["control"];
    error?: { message?: string };
    companies: CompanyOptions;
    /** The actor holds `company:access:all`: the list may stay empty (BR3). */
    optional: boolean;
};

/** The field Perusahaan of the create panel: one multi-select of the lookup, or the empty-list message (AC23). */
export function CreateCompanyField({ control, error, companies, optional }: Props) {
    return (
        <div className="space-y-1.5">
            <MultiSelectForm
                control={control}
                name="company_ids"
                label="Perusahaan"
                placeholder="Pilih satu atau lebih"
                options={companies.options}
                isLoading={companies.isLoading}
                error={error}
                required={!optional}
                canSearching
            />
            {companies.isEmpty ? <p className="text-xs text-destructive">{NO_COMPANY_MESSAGE}</p> : null}
            {companies.isError ? (
                <p role="alert" className="text-xs text-destructive">
                    Daftar perusahaan gagal dimuat.{" "}
                    <Button type="button" variant="link" size="sm" className="h-auto p-0 text-xs" onClick={companies.refetch}>
                        Coba lagi
                    </Button>
                </p>
            ) : null}
            {optional && !companies.isEmpty && !error ? <p className="text-xs text-muted-foreground">{GROUP_HINT}</p> : null}
        </div>
    );
}
