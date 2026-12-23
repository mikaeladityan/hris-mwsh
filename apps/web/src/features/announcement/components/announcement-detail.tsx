import { useState } from "react";
import { usePageTitle } from "@/components/providers/page-title";
import { TableLoadError } from "@/components/table-load-error";
import { Card, CardContent } from "@/components/ui/card";
import { Skeleton } from "@/components/ui/skeleton";
import type { ResponseAnnouncementDTO, ResponseAnnouncementVersionDTO } from "@/lib/contract-types";
import { MarkdownLite } from "@/lib/markdown-lite";
import { formatWib } from "@/lib/utils";
import { summarizeAudience } from "../announcement.labels";
import { useAnnouncementDetail, useAnnouncementDetailState, useAnnouncementVersion } from "../use.announcement";
import { useArchiveSlot, useExpireSlot, usePublishSlot, useScheduleSlot } from "../use.announcement-form";
import { AnnouncementStatusBadge } from "./announcement-status-badge";
import { DetailActions } from "./detail-actions";
import { ArchiveDialog, ExpireDialog } from "./end-dialogs";
import { PublishDialog } from "./publish-dialog";
import { RecipientTable } from "./recipient-table";
import { VersionHistory } from "./version-history";

export type DetailDialog = "publish" | "expire" | "archive";

const formatDay = (day: string) =>
  new Date(`${day}T00:00:00Z`).toLocaleDateString("id-ID", { timeZone: "UTC", day: "2-digit", month: "short", year: "numeric" });

/**
 * `/announcement/$id`: object page, display (announcement/ui.md; DS-F03). The header shows the title, the status, the
 * version, and the actions. The sections are Isi, Audiens, Konfirmasi, and Riwayat Versi. The shown version is in the URL.
 */
export function AnnouncementDetail({ id }: { id: string }) {
  const detail = useAnnouncementDetail(id);
  const urlState = useAnnouncementDetailState();
  const currentNumber = detail.data?.current_version.number;
  const shownNumber = urlState.state.version ?? currentNumber;
  const isCurrent = shownNumber !== undefined && shownNumber === currentNumber;
  // The detail holds the current version with its counts; another version comes from its own read.
  const other = useAnnouncementVersion(id, detail.data && !isCurrent ? shownNumber : undefined);
  const version = isCurrent ? detail.data?.current_version : other.data;

  if (detail.isError || (!isCurrent && other.isError)) {
    return <TableLoadError object="pengumuman" onRetry={() => void (detail.isError ? detail.refetch() : other.refetch())} />;
  }
  if (!detail.data || !version) {
    return (
      <div className="space-y-3" aria-busy="true">
        <Skeleton className="h-8 w-1/2" />
        <Skeleton className="h-40 w-full" />
      </div>
    );
  }
  return <DetailBody detail={detail.data} version={version} urlState={urlState} />;
}

interface BodyProps {
  detail: ResponseAnnouncementDTO;
  version: ResponseAnnouncementVersionDTO;
  urlState: ReturnType<typeof useAnnouncementDetailState>;
}

function DetailBody({ detail, version, urlState }: BodyProps) {
  usePageTitle(version.title);
  const [dialog, setDialog] = useState<DetailDialog | null>(null);
  // One attempt slot per command lives here, in the component that stays mounted while a dialog hides (FS12).
  const publishSlot = usePublishSlot();
  const scheduleSlot = useScheduleSlot();
  const expireSlot = useExpireSlot();
  const archiveSlot = useArchiveSlot();
  const closeDialog = (open: boolean) => !open && setDialog(null);
  const { scope, detail: audienceDetail } = summarizeAudience({
    audience_mode: detail.audience.audience_mode,
    all_companies: detail.audience.all_companies,
    companies: detail.audience.companies,
    employee_type_count: detail.audience.employee_types.length,
    division_count: detail.audience.divisions.length,
    position_count: detail.audience.positions.length,
    location_count: detail.audience.locations.length,
    employee_count: detail.audience.employees.length,
  });
  const correction = detail.current_version.status === "PUBLISHED" ? detail.open_version : null;

  return (
    <div className="flex w-full flex-col gap-5">
      {correction ? (
        <p role="status" className="rounded-md border border-info/25 bg-info/10 p-3 text-sm text-info">
          {correction.status === "SCHEDULED" && correction.publish_at
            ? `Koreksi versi ${correction.number} dijadwalkan terbit pada ${formatWib(correction.publish_at)}.`
            : `Koreksi versi ${correction.number} masih berupa draf.`}
        </p>
      ) : null}

      <div className="flex flex-wrap items-start justify-between gap-3">
        <div className="space-y-1">
          <h1 className="text-2xl font-bold tracking-tight md:text-[28px]">{version.title}</h1>
          <div className="flex flex-wrap items-center gap-2 text-sm text-muted-foreground">
            <AnnouncementStatusBadge status={version.status} />
            <span className="tabular-nums">{`Versi ${version.number}`}</span>
            {version.published_at ? <span>{`Terbit ${formatWib(version.published_at)}`}</span> : null}
            {version.status === "SCHEDULED" && version.publish_at ? <span>{`Terbit ${formatWib(version.publish_at)}`}</span> : null}
            {version.display_ends_at ? <span>{`Tampil sampai ${formatWib(version.display_ends_at)}`}</span> : null}
            {version.ack_required ? (
              <span>{version.due_date ? `Konfirmasi wajib · Tenggat ${formatDay(version.due_date)}` : "Konfirmasi wajib"}</span>
            ) : null}
          </div>
        </div>
        <DetailActions
          detail={detail}
          version={version}
          onPublish={() => setDialog("publish")}
          onExpire={() => setDialog("expire")}
          onArchive={() => setDialog("archive")}
        />
      </div>

      <Card className="rounded-md border-border shadow-none">
        <CardContent className="space-y-6 p-4 md:p-6">
          <section aria-labelledby="content-title" className="space-y-2">
            <h2 id="content-title" className="text-sm font-semibold">Isi</h2>
            <MarkdownLite text={version.body} />
          </section>

          <section aria-labelledby="audience-title" className="space-y-1">
            <h2 id="audience-title" className="text-sm font-semibold">Audiens</h2>
            <p className="text-sm">{scope}</p>
            <p className="text-sm text-muted-foreground">
              {`${audienceDetail} · ${detail.recipients_fixed_at ? "Tetap" : "Belum tetap"} · ${version.recipient_count.toLocaleString("id-ID")} penerima`}
            </p>
          </section>

          {version.ack_required ? (
            <section aria-labelledby="ack-title" className="space-y-3">
              <h2 id="ack-title" className="text-sm font-semibold">Konfirmasi</h2>
              <p className="text-sm">
                {`${(version.ack_count ?? 0).toLocaleString("id-ID")} dari ${version.recipient_count.toLocaleString("id-ID")} sudah konfirmasi`}
                {version.pending_count !== null ? (
                  <span className="text-muted-foreground">{` · ${version.pending_count.toLocaleString("id-ID")} belum`}</span>
                ) : null}
              </p>
              <RecipientTable
                announcementId={detail.id}
                number={version.number}
                state={urlState.state}
                onAckStatus={urlState.setAckStatus}
                onPage={urlState.setAckPage}
              />
            </section>
          ) : null}

          <VersionHistory versions={detail.versions} shown={version.number} onSelect={urlState.setVersion} />
        </CardContent>
      </Card>

      <PublishDialog
        open={dialog === "publish"}
        onOpenChange={closeDialog}
        announcementId={detail.id}
        version={version}
        correction={detail.recipients_fixed_at !== null}
        publishSlot={publishSlot}
        scheduleSlot={scheduleSlot}
      />
      <ExpireDialog open={dialog === "expire"} onOpenChange={closeDialog} announcementId={detail.id} number={version.number} slot={expireSlot} />
      <ArchiveDialog open={dialog === "archive"} onOpenChange={closeDialog} announcementId={detail.id} number={version.number} slot={archiveSlot} />
    </div>
  );
}
