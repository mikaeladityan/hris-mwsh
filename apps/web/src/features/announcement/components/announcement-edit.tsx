import { useState } from "react";
import { Link, useNavigate } from "@tanstack/react-router";
import { zodResolver } from "@hookform/resolvers/zod";
import { useForm } from "react-hook-form";
import { usePageTitle } from "@/components/providers/page-title";
import { TableLoadError } from "@/components/table-load-error";
import { Button } from "@/components/ui/button";
import { Card, CardContent } from "@/components/ui/card";
import { Skeleton } from "@/components/ui/skeleton";
import { apiErrorCode } from "@/lib/api-error";
import type { ResponseAnnouncementDTO, ResponseAnnouncementVersionDTO } from "@/lib/contract-types";
import { showAnnouncementServerError } from "../announcement-form-errors";
import {
  AnnouncementFormSchema,
  toAnnouncementFormValues,
  toAnnouncementUpdateRequest,
  type AnnouncementFormValues,
} from "../announcement.schema";
import { useAnnouncementDetail, useAnnouncementVersion } from "../use.announcement";
import { useFormAnnouncementUpdate } from "../use.announcement-form";
import { AnnouncementForm } from "./announcement-form";

interface Props {
  id: string;
  /** The `version` search param. Without it the edit targets the open version, else the current one. */
  version?: number;
}

/** `/announcement/$id/edit`: edit one DRAFT version. A correction of a published announcement keeps the audience fixed (BR10). */
export function AnnouncementEdit({ id, version }: Props) {
  usePageTitle("Ubah Draf");
  const detail = useAnnouncementDetail(id);
  const target = version ?? detail.data?.open_version?.number ?? detail.data?.current_version.number;
  const loadedVersion = useAnnouncementVersion(id, version !== undefined || detail.data ? target : undefined);

  return (
    <div className="flex w-full flex-col gap-5">
      <h1 className="text-lg font-semibold">Ubah Draf</h1>
      <Card>
        <CardContent>
          {detail.isError || loadedVersion.isError ? (
            <TableLoadError
              object="pengumuman"
              onRetry={() => {
                void detail.refetch();
                void loadedVersion.refetch();
              }}
            />
          ) : detail.data && loadedVersion.data ? (
            <EditBody id={id} detail={detail.data} version={loadedVersion.data} onStale={() => void detail.refetch()} />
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

interface BodyProps {
  id: string;
  detail: ResponseAnnouncementDTO;
  version: ResponseAnnouncementVersionDTO;
  onStale: () => void;
}

function EditBody({ id, detail, version, onStale }: BodyProps) {
  if (version.status !== "DRAFT") {
    return (
      <div className="space-y-3">
        <p role="alert" className="text-sm">Versi ini bukan draf, sehingga tidak dapat diubah.</p>
        <Button asChild variant="outline">
          <Link to="/announcement/$id" params={{ id }}>Lihat Pengumuman</Link>
        </Button>
      </div>
    );
  }
  // The key starts the form again when a reload brings a newer save (L556).
  return <EditForm key={`${version.id}:${version.number}:${detail.updated_at}`} id={id} detail={detail} version={version} onStale={onStale} />;
}

function EditForm({ id, detail, version, onStale }: BodyProps) {
  const navigate = useNavigate();
  const update = useFormAnnouncementUpdate();
  const [formError, setFormError] = useState<string | null>(null);
  const audienceLocked = detail.recipients_fixed_at !== null;

  const form = useForm<AnnouncementFormValues>({
    resolver: zodResolver(AnnouncementFormSchema),
    defaultValues: toAnnouncementFormValues(detail, version),
  });

  const onSubmit = async (values: AnnouncementFormValues) => {
    setFormError(null);
    try {
      await update.mutateAsync({ id, number: version.number, body: toAnnouncementUpdateRequest(values, { audienceLocked }) });
      await navigate({ to: "/announcement/$id", params: { id } });
    } catch (error) {
      // A 409 NOT_DRAFT means another save or a publish moved the version: reload to show the real state.
      if (apiErrorCode(error) === "NOT_DRAFT") return onStale();
      showAnnouncementServerError(error, form, setFormError);
    }
  };

  return (
    <AnnouncementForm
      form={form}
      onSubmit={onSubmit}
      onCancel={() => void navigate({ to: "/announcement/$id", params: { id } })}
      submitLabel="Simpan"
      pending={update.isPending}
      formError={formError}
      locked={audienceLocked ? { announcementId: id, audience: detail.audience } : undefined}
      initialEmployees={detail.audience.employees}
    />
  );
}
