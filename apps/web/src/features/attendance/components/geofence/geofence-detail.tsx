import { useState } from "react";
import { Link } from "@tanstack/react-router";
import { ArrowLeft, Lock, Plus } from "lucide-react";
import { Can } from "@/components/auth/can";
import { usePageTitle } from "@/components/providers/page-title";
import { RouteError } from "@/components/route-error";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Card, CardContent, CardHeader, CardTitle } from "@/components/ui/card";
import { ConfirmDialog } from "@/components/ui/dialog/dialog.confirm";
import { Skeleton } from "@/components/ui/skeleton";
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from "@/components/ui/table";
import { ApiClientError } from "@/lib/api-error";
import type { AttendanceGeofenceVersionDTO } from "@/lib/contract-types";
import { PERMISSIONS } from "@/shared/permissions";
import { VERSION_STATE_LABELS } from "@/features/attendance/attendance.labels";
import { canCancelVersion } from "@/features/attendance/geofence-form.schema";
import { mapLink } from "@/features/attendance/history.logic";
import { formatDateHeading } from "@/features/attendance/today.logic";
import { useAttendanceGeofenceLocation } from "@/features/attendance/use.attendance";
import { useActionGeofenceVersionCancel } from "@/features/attendance/use.attendance-actions";

const head = (label: string) => <TableHead className="text-[9px] font-black uppercase">{label}</TableHead>;

function VersionCard({ version, onCancel }: { version: AttendanceGeofenceVersionDTO; onCancel: (version: AttendanceGeofenceVersionDTO) => void }) {
  return (
    <Card data-testid="version-card" data-state={version.state} className="rounded-md border-border shadow-none">
      <CardHeader className="flex-row items-center justify-between gap-2">
        <CardTitle className="flex flex-wrap items-center gap-2 text-sm">
          Berlaku {formatDateHeading(version.valid_from)}
          {version.valid_until ? ` sampai sebelum ${formatDateHeading(version.valid_until)}` : " tanpa batas akhir"}
          <Badge variant={version.state === "ACTIVE" ? "default" : "secondary"}>{VERSION_STATE_LABELS[version.state]}</Badge>
          {version.in_use && (
            <Badge variant="outline" data-testid="locked-mark">
              <Lock aria-hidden className="mr-1 size-3" /> Terkunci
            </Badge>
          )}
        </CardTitle>
        {canCancelVersion(version) && (
          <Can perm={PERMISSIONS.attendance.geofenceManage}>
            <Button type="button" variant="outline" size="sm" onClick={() => onCancel(version)}>
              Batalkan Versi
            </Button>
          </Can>
        )}
      </CardHeader>
      <CardContent className="overflow-auto">
        <Table>
          <TableHeader>
            <TableRow>
              {head("Nama")}
              {head("Latitude")}
              {head("Longitude")}
              {head("Radius (m)")}
              {head("Peta")}
            </TableRow>
          </TableHeader>
          <TableBody>
            {version.zones.map((zone) => (
              <TableRow key={zone.id}>
                <TableCell className="font-medium">{zone.name}</TableCell>
                <TableCell className="tabular-nums">{zone.latitude}</TableCell>
                <TableCell className="tabular-nums">{zone.longitude}</TableCell>
                <TableCell className="tabular-nums">{zone.radius_m}</TableCell>
                <TableCell>
                  <a href={mapLink(zone.latitude, zone.longitude)} target="_blank" rel="noopener noreferrer" className="text-primary underline">
                    Buka di Peta
                  </a>
                </TableCell>
              </TableRow>
            ))}
          </TableBody>
        </Table>
      </CardContent>
    </Card>
  );
}

/**
 * `/attendance/geofences/$locationId`: object page of a location with its versions and their zones (attendance ui.md → Titik
 * Absen). A used version is locked (AC12). `Batalkan Versi` shows only for a version that has not begun and was never used.
 */
export function GeofenceDetail({ locationId }: { locationId: string }) {
  usePageTitle("Titik Absen");
  const { data, isLoading, isError, error, refetch } = useAttendanceGeofenceLocation(locationId);
  const cancel = useActionGeofenceVersionCancel();
  const [target, setTarget] = useState<AttendanceGeofenceVersionDTO | null>(null);
  // One key for each opening of the dialog: a repeat of the same confirm is the same command (FS10).
  const [key, setKey] = useState(() => crypto.randomUUID());

  if (isLoading) return <Skeleton data-testid="geofence-skeleton" className="h-64 w-full" />;
  if (isError || !data) {
    if (error instanceof ApiClientError && error.status === 404) {
      return <p className="py-20 text-center text-sm text-muted-foreground">Lokasi tidak ditemukan.</p>;
    }
    return <RouteError error={error} reset={() => void refetch()} title="Gagal Memuat Data" />;
  }

  return (
    <div className="flex w-full flex-col gap-6">
      <div className="flex flex-wrap items-center justify-between gap-2">
        <div className="flex flex-col gap-1">
          <Button asChild variant="ghost" size="sm" className="w-fit px-0">
            <Link to="/attendance/geofences" search={{ company_id: undefined, page: undefined }}>
              <ArrowLeft aria-hidden className="mr-1 size-4" /> Titik Absen
            </Link>
          </Button>
          <h1 className="text-2xl font-bold tracking-tight md:text-[28px]">{data.location_name}</h1>
          <p className="text-sm text-muted-foreground">Zona waktu {data.time_zone}</p>
        </div>
        <Can perm={PERMISSIONS.attendance.geofenceManage}>
          <Button asChild>
            <Link to="/attendance/geofences/$locationId/versions/new" params={{ locationId }}>
              <Plus aria-hidden className="mr-1 size-4" /> Buat Versi
            </Link>
          </Button>
        </Can>
      </div>

      {data.versions.length === 0 ? (
        <p className="py-10 text-center text-sm text-muted-foreground">Belum ada titik absen. Buat versi pertama.</p>
      ) : (
        data.versions.map((version) => (
          <VersionCard
            key={version.id}
            version={version}
            onCancel={(chosen) => {
              setKey(crypto.randomUUID());
              setTarget(chosen);
            }}
          />
        ))
      )}

      <ConfirmDialog
        open={target !== null}
        onOpenChange={(open) => !open && setTarget(null)}
        title="Batalkan Versi"
        description="Versi ini belum berlaku dan belum dipakai. Setelah dibatalkan, versi tidak dapat dipakai lagi."
        confirmLabel="Batalkan Versi"
        cancelLabel="Kembali"
        variant="destructive"
        isPending={cancel.isPending}
        onConfirm={async () => {
          if (!target) return;
          await cancel.mutateAsync({ locationId, versionId: target.id, body: { row_version: target.row_version, idempotency_key: key } });
        }}
      />
    </div>
  );
}
