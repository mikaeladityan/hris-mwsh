import { useMemo, useState } from "react";
import { useNavigate } from "@tanstack/react-router";
import { zodResolver } from "@hookform/resolvers/zod";
import { useForm } from "react-hook-form";
import { usePageTitle } from "@/components/providers/page-title";
import { TableLoadError } from "@/components/table-load-error";
import { Card, CardContent } from "@/components/ui/card";
import { Skeleton } from "@/components/ui/skeleton";
import type { ResponseAnnouncementFormConfigDTO } from "@/lib/contract-types";
import { showAnnouncementServerError } from "../announcement-form-errors";
import {
  AnnouncementFormSchema,
  defaultDisplayEndsOn,
  toAnnouncementCreateRequest,
  type AnnouncementFormValues,
} from "../announcement.schema";
import { useAnnouncementFormConfig } from "../use.announcement";
import { useFormAnnouncementCreate } from "../use.announcement-form";
import { AnnouncementForm } from "./announcement-form";

/** `/announcement/new`: the Settings defaults load first, then the form opens with them (AC21). */
export function AnnouncementCreate() {
  usePageTitle("Pengumuman Baru");
  const config = useAnnouncementFormConfig();

  return (
    <div className="flex w-full flex-col gap-5">
      <h1 className="text-lg font-semibold">Pengumuman Baru</h1>
      <Card>
        <CardContent>
          {config.isError ? (
            <TableLoadError object="pengaturan pengumuman" onRetry={() => void config.refetch()} />
          ) : config.data ? (
            <CreateForm config={config.data} />
          ) : (
            <div className="space-y-3" aria-busy="true">
              <Skeleton className="h-9 w-full" />
              <Skeleton className="h-40 w-full" />
            </div>
          )}
        </CardContent>
      </Card>
    </div>
  );
}

function CreateForm({ config }: { config: ResponseAnnouncementFormConfigDTO }) {
  const navigate = useNavigate();
  const create = useFormAnnouncementCreate();
  const [formError, setFormError] = useState<string | null>(null);

  const defaultValues = useMemo<AnnouncementFormValues>(
    () => ({
      title: "",
      body: "",
      ack_required: config.ack_required_default,
      due_date: "",
      display_ends_on: defaultDisplayEndsOn(config.default_display_days, new Date()),
      audience_mode: "filters",
      all_companies: false,
      company_ids: [],
      employee_type_ids: [],
      division_ids: [],
      position_ids: [],
      location_ids: [],
      employee_ids: [],
    }),
    [config],
  );
  const form = useForm<AnnouncementFormValues>({ resolver: zodResolver(AnnouncementFormSchema), defaultValues });

  const onSubmit = async (values: AnnouncementFormValues) => {
    setFormError(null);
    try {
      const created = await create.mutateAsync(toAnnouncementCreateRequest(values));
      await navigate({ to: "/announcement/$id", params: { id: created.id } });
    } catch (error) {
      showAnnouncementServerError(error, form, setFormError);
    }
  };

  return (
    <AnnouncementForm
      form={form}
      onSubmit={onSubmit}
      onCancel={() => void navigate({ to: "/announcement" })}
      submitLabel="Buat Draf"
      pending={create.isPending}
      formError={formError}
      defaultDisplayDays={config.default_display_days}
    />
  );
}
