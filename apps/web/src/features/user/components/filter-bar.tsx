import { Can } from "@/components/auth/can";
import { SelectFilter } from "@/components/ui/form/select";
import { PERMISSIONS } from "@/shared/permissions";

const WITHOUT_COMPANY = "without_company";
const COMPANY_FILTER_OPTIONS = [{ value: WITHOUT_COMPANY, label: "Tanpa perusahaan" }];

type CompanyFilterProps = {
    /** The URL param `without_company` (FD04). */
    withoutCompany: boolean | undefined;
    onChange: (withoutCompany: boolean | undefined) => void;
};

/**
 * Filter "Semua Perusahaan" with one option, "Tanpa perusahaan" (AC22). Only a holder of `company:access:all` sees it
 * (DS-O03): the API answers 403 to any other caller. `<Can>` is UX only; the API is the authority.
 */
export function CompanyFilter({ withoutCompany, onChange }: CompanyFilterProps) {
    return (
        <Can perm={PERMISSIONS.company.accessAll}>
            <SelectFilter
                aria-label="Filter perusahaan"
                value={withoutCompany ? WITHOUT_COMPANY : null}
                onChange={() => onChange(true)}
                onReset={() => onChange(undefined)}
                options={COMPANY_FILTER_OPTIONS}
                placeholder="Semua Perusahaan"
                className="min-w-[160px]"
            />
        </Can>
    );
}
