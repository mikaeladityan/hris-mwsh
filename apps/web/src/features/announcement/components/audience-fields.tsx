import { useFormContext, useWatch } from "react-hook-form";
import { CheckboxForm } from "@/components/ui/form/checkbox";
import { MultiSelectForm } from "@/components/ui/form/multi.select";
import { Label } from "@/components/ui/label";
import { RadioGroup, RadioGroupItem } from "@/components/ui/radio-group";
import { usePermissions } from "@/features/auth/use.permissions";
import { useDivisionLookup, usePositionLookup } from "@/features/organization/use.organization";
import { useLookupCompanies, useLookupLocations, useLookupReferenceItems } from "@/features/settings/lookup/use.lookup";
import { useDebounce } from "@/shared/hooks";
import { PERMISSIONS } from "@/shared/permissions";
import type { QueryAnnouncementAudienceCountDTO, ResponseAnnouncementDTO } from "@/lib/contract-types";
import type { AnnouncementFormValues } from "../announcement.schema";
import { ALL_COMPANIES_LABEL, summarizeAudience } from "../announcement.labels";
import { useAudienceCount } from "../use.announcement";
import { EmployeePicker, type PickedEmployee } from "./employee-picker";

interface Props {
  /** A correction of a published announcement: the audience is fixed (BR10) and shows as read-only text. */
  locked?: { announcementId: string; audience: ResponseAnnouncementDTO["audience"] };
  /** The employees of a stored audience: their names show before any search. */
  initialEmployees?: readonly PickedEmployee[];
}

const toOptions = (items: ReadonlyArray<{ id: string; name: string }> | undefined) =>
  (items ?? []).map((item) => ({ value: item.id, label: item.name }));

const pagesOf = <T,>(data: { pages: Array<{ items: T[] }> } | undefined): T[] => data?.pages.flatMap((page) => page.items) ?? [];

/** The audience block of the form (announcement/ui.md, BR6, AC11 to AC16): two modes, never shown together. */
export function AudienceFields({ locked, initialEmployees }: Props) {
  const form = useFormContext<AnnouncementFormValues>();
  const { has } = usePermissions();
  const values = useWatch({ control: form.control });
  const errors = form.formState.errors;
  const mode = values.audience_mode ?? "filters";

  const companies = useLookupCompanies({});
  const employeeTypes = useLookupReferenceItems("employee_type", {});
  const divisions = useDivisionLookup();
  const positions = usePositionLookup();
  const locations = useLookupLocations({});

  const countQuery = locked ? { announcement_id: locked.announcementId } : toCountQuery(values);
  const debouncedKey = useDebounce(countQuery ? JSON.stringify(countQuery) : "", 400);
  const count = useAudienceCount(debouncedKey ? (JSON.parse(debouncedKey) as QueryAnnouncementAudienceCountDTO) : null);

  if (locked) {
    const stored = locked.audience;
    const { scope, detail } = summarizeAudience({
      audience_mode: stored.audience_mode,
      all_companies: stored.all_companies,
      companies: stored.companies,
      employee_type_count: stored.employee_types.length,
      division_count: stored.divisions.length,
      position_count: stored.positions.length,
      location_count: stored.locations.length,
      employee_count: stored.employees.length,
    });
    return (
      <section aria-labelledby="audience-title" className="space-y-2">
        <h2 id="audience-title" className="text-sm font-semibold">Audiens</h2>
        <p className="text-sm">{scope}</p>
        <p className="text-sm text-muted-foreground">{detail}</p>
        <p className="text-xs text-muted-foreground">Audiens tidak dapat diubah setelah pengumuman terbit.</p>
        {count.data ? <RecipientCount value={count.data.matching_count} fixed /> : null}
      </section>
    );
  }

  return (
    <section aria-labelledby="audience-title" className="space-y-4">
      <h2 id="audience-title" className="text-sm font-semibold">Audiens</h2>
      <RadioGroup
        aria-label="Cakupan"
        value={mode}
        onValueChange={(next) => form.setValue("audience_mode", next as AnnouncementFormValues["audience_mode"], { shouldDirty: true })}
        className="gap-2"
      >
        <div className="flex items-center gap-2">
          <RadioGroupItem id="audience-mode-filter" value="filters" />
          <Label htmlFor="audience-mode-filter">Filter</Label>
        </div>
        <div className="flex items-center gap-2">
          <RadioGroupItem id="audience-mode-employees" value="employees" />
          <Label htmlFor="audience-mode-employees">Karyawan tertentu</Label>
        </div>
      </RadioGroup>
      {errors.audience_mode?.message ? (
        <p role="alert" className="text-xs text-destructive">{errors.audience_mode.message}</p>
      ) : null}

      {mode === "filters" ? (
        <div className="grid gap-4 md:grid-cols-2">
          {has(PERMISSIONS.company.accessAll) ? (
            <CheckboxForm
              name="all_companies"
              control={form.control}
              label={ALL_COMPANIES_LABEL}
              error={errors.all_companies}
            />
          ) : null}
          <MultiSelectForm
            name="company_ids"
            control={form.control}
            label="Perusahaan"
            placeholder="Pilih perusahaan"
            options={toOptions(pagesOf(companies.data))}
            isLoading={companies.isLoading}
            error={errors.company_ids as { message?: string } | undefined}
          />
          <MultiSelectForm
            name="employee_type_ids"
            control={form.control}
            label="Tipe karyawan"
            placeholder="Pilih tipe karyawan"
            options={toOptions(pagesOf(employeeTypes.data))}
            isLoading={employeeTypes.isLoading}
            error={errors.employee_type_ids as { message?: string } | undefined}
          />
          <MultiSelectForm
            name="division_ids"
            control={form.control}
            label="Divisi"
            placeholder="Pilih divisi"
            options={toOptions(divisions.data?.items)}
            isLoading={divisions.isLoading}
            error={errors.division_ids as { message?: string } | undefined}
          />
          <MultiSelectForm
            name="position_ids"
            control={form.control}
            label="Posisi"
            placeholder="Pilih posisi"
            options={toOptions(positions.data?.items)}
            isLoading={positions.isLoading}
            error={errors.position_ids as { message?: string } | undefined}
          />
          <MultiSelectForm
            name="location_ids"
            control={form.control}
            label="Lokasi"
            placeholder="Pilih lokasi"
            options={toOptions(pagesOf(locations.data))}
            isLoading={locations.isLoading}
            error={errors.location_ids as { message?: string } | undefined}
          />
        </div>
      ) : (
        <EmployeePicker
          value={values.employee_ids ?? []}
          onChange={(ids) => form.setValue("employee_ids", ids, { shouldDirty: true, shouldValidate: form.formState.isSubmitted })}
          initial={initialEmployees}
          error={errors.employee_ids as { message?: string } | undefined}
        />
      )}
      {count.data ? <RecipientCount value={count.data.matching_count} fixed={count.data.fixed} /> : null}
    </section>
  );
}

function RecipientCount({ value, fixed }: { value: number; fixed: boolean }) {
  return (
    <p className="text-sm">
      <span className="text-muted-foreground">{fixed ? "Jumlah penerima" : "Jumlah penerima hari ini"}: </span>
      <span className="font-semibold tabular-nums">{value.toLocaleString("id-ID")}</span>
    </p>
  );
}

/**
 * A GET server function puts its input in the request URL. 150 ids of 36 characters stay near 6 KB, under the common
 * 8 KB limit. A longer list skips the helper: the picker already shows how many employees HR chose.
 */
export const COUNT_EMPLOYEE_IDS_MAX = 150;

/** The helper read stays idle until the audience is complete: a filter or a listed employee exists. */
export function toCountQuery(values: Partial<AnnouncementFormValues>): QueryAnnouncementAudienceCountDTO | null {
  if (values.audience_mode === "employees") {
    return values.employee_ids && values.employee_ids.length > 0 && values.employee_ids.length <= COUNT_EMPLOYEE_IDS_MAX
      ? { audience_mode: "employees", employee_ids: values.employee_ids }
      : null;
  }
  const hasScope = values.all_companies === true || (values.company_ids?.length ?? 0) > 0;
  if (!hasScope) return null;
  return {
    audience_mode: "filters",
    all_companies: values.all_companies === true ? true : undefined,
    company_ids: values.company_ids,
    employee_type_ids: values.employee_type_ids,
    division_ids: values.division_ids,
    position_ids: values.position_ids,
    location_ids: values.location_ids,
  };
}
