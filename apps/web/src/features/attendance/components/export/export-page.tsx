import { zodResolver } from "@hookform/resolvers/zod";
import { useForm } from "react-hook-form";
import { AttendanceDataPullSchema, toQueryAttendanceExport, type AttendanceDataPullFormValues } from "@hris/shared/attendance/data-pull.schema";
import { usePageTitle } from "@/components/providers/page-title";
import { Button } from "@/components/ui/button";
import { Card, CardContent } from "@/components/ui/card";
import { DatePickerForm } from "@/components/ui/form/date-picker";
import { Form } from "@/components/ui/form/main";
import { SelectForm } from "@/components/ui/form/select";
import { useDivisionLookup } from "@/features/organization/use.organization";
import { useActionAttendanceExport, type ExportFailure } from "@/features/attendance/use.attendance-export";

/**
 * `/attendance/export`: an initial page with a form (attendance ui.md → Tarik Data). `Unduh CSV` is the one primary action;
 * `Cetak PDF` is secondary and opens the print host. The range is at most 366 days, both ends counted (BR29, AC40). The pull
 * holds no selfie, no GPS, and no original time, and it writes an activity line (S18).
 */
export function ExportPage() {
  usePageTitle("Tarik Data");
  const divisions = useDivisionLookup({});
  const action = useActionAttendanceExport();
  const form = useForm<AttendanceDataPullFormValues>({
    resolver: zodResolver(AttendanceDataPullSchema),
    defaultValues: { from: "", until: "", division_id: undefined },
  });

  const showFailure = (failure: ExportFailure | null) => {
    if (failure?.field === "until") form.setError("until", { type: "server", message: failure.message });
  };

  const csv = form.handleSubmit(async (values) => showFailure(await action.downloadCsv(toQueryAttendanceExport(AttendanceDataPullSchema.parse(values)))));

  // The print host opens its tab in the click task. Nothing may be awaited before `printPdf`, so the check is synchronous.
  const print = () => {
    const parsed = AttendanceDataPullSchema.safeParse(form.getValues());
    if (!parsed.success) {
      void form.trigger();
      return;
    }
    void action.printPdf(toQueryAttendanceExport(parsed.data)).then(showFailure);
  };

  const busy = action.pending !== null;
  return (
    <div className="flex w-full flex-col gap-6">
      <h1 className="text-2xl font-bold tracking-tight md:text-[28px]">Tarik Data</h1>
      <Card className="rounded-md border-border shadow-none">
        <CardContent className="p-4 md:max-w-xl md:p-6">
          <Form methods={form} noValidate onSubmit={csv} className="flex flex-col gap-4">
            <DatePickerForm name="from" control={form.control} label="Dari" required error={form.formState.errors.from} />
            <DatePickerForm name="until" control={form.control} label="Sampai" required error={form.formState.errors.until} />
            <SelectForm
              name="division_id"
              control={form.control}
              label="Divisi"
              options={(divisions.data?.items ?? []).map((item) => ({ value: item.id, label: item.name }))}
              isLoading={divisions.isLoading}
              canSearching
              placeholder="Semua Divisi"
              error={form.formState.errors.division_id}
            />
            <p className="text-sm text-muted-foreground">Rentang tanggal maksimal 366 hari. Data tidak memuat foto dan titik lokasi.</p>
            <div className="flex flex-wrap items-center gap-2">
              <Button type="submit" disabled={busy}>
                {action.pending === "csv" ? "Mengunduh..." : "Unduh CSV"}
              </Button>
              <Button type="button" variant="outline" disabled={busy} onClick={print}>
                {action.pending === "print" ? "Menyiapkan..." : "Cetak PDF"}
              </Button>
            </div>
          </Form>
        </CardContent>
      </Card>
    </div>
  );
}
