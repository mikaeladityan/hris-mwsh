import { zodResolver } from "@hookform/resolvers/zod";
import { Link, useNavigate } from "@tanstack/react-router";
import { ArrowLeft, Plus, Trash2 } from "lucide-react";
import { useFieldArray, useForm } from "react-hook-form";
import { usePageTitle } from "@/components/providers/page-title";
import { Button } from "@/components/ui/button";
import { Card, CardContent } from "@/components/ui/card";
import { DatePickerForm } from "@/components/ui/form/date-picker";
import { InputForm } from "@/components/ui/form/input";
import { Form } from "@/components/ui/form/main";
import { SubmitFlowNotices } from "@/components/ui/submit-flow-notices";
import { useSubmitFlow } from "@/hooks/use-submit-flow";
import {
  EMPTY_ZONE,
  GeofenceVersionFormSchema,
  toGeofenceVersionCommand,
  type GeofenceVersionFormValues,
} from "@/features/attendance/geofence-form.schema";
import { mapLink } from "@/features/attendance/history.logic";
import { useAttendanceGeofenceLocation } from "@/features/attendance/use.attendance";
import {
  useFormGeofenceVersion,
  useGeofenceVersionSlot,
  type GeofenceVersionCommand,
} from "@/features/attendance/use.attendance-commands";

/**
 * `/attendance/geofences/$locationId/versions/new`: a create page with line items (attendance ui.md → Titik Absen, DS-F04,
 * D4). HR types numbers for each zone and may open the point on an external map: no map picker and no tile provider.
 * A used version is never edited, so a change is always a new version (BR11).
 */
export function GeofenceVersionPage({ locationId }: { locationId: string }) {
  usePageTitle("Buat Versi Titik Absen");
  const navigate = useNavigate();
  const location = useAttendanceGeofenceLocation(locationId);
  const slot = useGeofenceVersionSlot();
  const write = useFormGeofenceVersion(slot, locationId);
  const form = useForm<GeofenceVersionFormValues>({
    resolver: zodResolver(GeofenceVersionFormSchema),
    defaultValues: { valid_from: "", zones: [{ ...EMPTY_ZONE }] },
  });
  const zones = useFieldArray({ control: form.control, name: "zones" });
  const flow = useSubmitFlow<GeofenceVersionFormValues, GeofenceVersionCommand, unknown>({
    form,
    write,
    toCommand: (values) => toGeofenceVersionCommand(GeofenceVersionFormSchema.parse(values)),
    onSent: () => void navigate({ to: "/attendance/geofences/$locationId", params: { locationId } }),
    failedMessage: "Versi Titik Absen gagal disimpan",
    // An overlap with a live version is a 409 (api.md): it shows at the start date.
    conflictField: "valid_from",
  });

  return (
    <div className="flex w-full flex-col gap-6">
      <div className="flex flex-col gap-1">
        <Button asChild variant="ghost" size="sm" className="w-fit px-0">
          <Link to="/attendance/geofences/$locationId" params={{ locationId }}>
            <ArrowLeft aria-hidden className="mr-1 size-4" /> {location.data?.location_name ?? "Titik Absen"}
          </Link>
        </Button>
        <h1 className="text-2xl font-bold tracking-tight md:text-[28px]">Buat Versi Titik Absen</h1>
      </div>

      <Form methods={form} noValidate onSubmit={flow.onSubmit} className="flex flex-col gap-4">
        <SubmitFlowNotices flow={flow} />
        <fieldset disabled={flow.readOnly} className="flex flex-col gap-4">
          <Card className="rounded-md border-border shadow-none">
            <CardContent className="p-4 md:max-w-sm md:p-6">
              <DatePickerForm name="valid_from" control={form.control} label="Berlaku Mulai" required error={form.formState.errors.valid_from} />
            </CardContent>
          </Card>

          {zones.fields.map((field, index) => {
            const errors = form.formState.errors.zones?.[index];
            const latitude = form.watch(`zones.${index}.latitude`);
            const longitude = form.watch(`zones.${index}.longitude`);
            return (
              <Card key={field.id} data-testid="zone-line" className="rounded-md border-border shadow-none">
                <CardContent className="grid gap-3 p-4 md:grid-cols-[2fr_1fr_1fr_1fr_auto] md:items-end md:p-6">
                  <InputForm name={`zones.${index}.name`} control={form.control} label="Nama" required maxLength={100} error={errors?.name} />
                  <InputForm name={`zones.${index}.latitude`} control={form.control} label="Latitude" type="number" step="any" blankNumberValue={null} required error={errors?.latitude} />
                  <InputForm name={`zones.${index}.longitude`} control={form.control} label="Longitude" type="number" step="any" blankNumberValue={null} required error={errors?.longitude} />
                  <InputForm name={`zones.${index}.radius_m`} control={form.control} label="Radius (m)" type="number" blankNumberValue={null} required error={errors?.radius_m} />
                  <div className="flex items-center gap-2">
                    {typeof latitude === "number" && typeof longitude === "number" && (
                      <a href={mapLink(latitude, longitude)} target="_blank" rel="noopener noreferrer" className="text-sm text-primary underline">
                        Buka di Peta
                      </a>
                    )}
                    <Button
                      type="button"
                      variant="ghost"
                      size="icon"
                      aria-label={`Hapus titik ${index + 1}`}
                      disabled={zones.fields.length === 1}
                      onClick={() => zones.remove(index)}
                    >
                      <Trash2 aria-hidden className="size-4" />
                    </Button>
                  </div>
                </CardContent>
              </Card>
            );
          })}
          {form.formState.errors.zones?.message && <p className="text-[0.8rem] font-medium text-destructive">{form.formState.errors.zones.message}</p>}
          {form.formState.errors.zones?.root?.message && <p className="text-[0.8rem] font-medium text-destructive">{form.formState.errors.zones.root.message}</p>}

          <div>
            <Button type="button" variant="outline" disabled={zones.fields.length >= 100} onClick={() => zones.append({ ...EMPTY_ZONE })}>
              <Plus aria-hidden className="mr-1 size-4" /> Tambah Titik
            </Button>
          </div>
        </fieldset>

        <div className="flex gap-2">
          <Button type="submit" disabled={flow.isSaving || flow.lockedByOther}>
            {flow.submitLabel}
          </Button>
          <Button asChild variant="ghost">
            <Link to="/attendance/geofences/$locationId" params={{ locationId }}>
              Batal
            </Link>
          </Button>
        </div>
      </Form>
    </div>
  );
}
