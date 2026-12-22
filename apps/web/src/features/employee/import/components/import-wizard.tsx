import { Link } from "@tanstack/react-router";
import { ChevronLeft } from "lucide-react";
import { Button } from "@/components/ui/button";
import { Stepper } from "@/components/ui/stepper";
import { ImportStepUpload } from "./import-step-upload";

const IMPORT_STEPS = [
    { id: "upload", label: "Unggah" },
    { id: "review", label: "Periksa" },
    { id: "submit", label: "Ajukan" },
] as const;

type ImportWizardProps = {
    /** The id of the staged batch from the URL search; none means step 1. */
    batchId?: string;
    /** The upload succeeded: the route puts the batch id in the URL, so a reload resumes. */
    onUploaded: (batchId: string) => void;
};

/**
 * The import wizard (`employee/ui.md` → Import wizard `/employee/import`): a stand-alone page with three steps.
 * The step comes from the URL: no batch is step 1. Steps 2 and 3 (T27) read the batch.
 */
export function ImportWizard({ batchId, onUploaded }: ImportWizardProps) {
    return (
        <div className="flex flex-col gap-6">
            <div className="flex flex-wrap items-center justify-between gap-2">
                <Button asChild variant="ghost" size="sm">
                    <Link to="/employee">
                        <ChevronLeft />
                        Daftar Karyawan
                    </Link>
                </Button>
                <Button asChild variant="outline" size="sm">
                    <Link to="/employee/import/batches">Riwayat Impor</Link>
                </Button>
            </div>
            <h1 className="text-xl font-semibold">Impor Karyawan</h1>
            <Stepper steps={IMPORT_STEPS} current={batchId ? 1 : 0} aria-label="Langkah impor" />
            {batchId ? (
                <Button asChild className="w-fit">
                    <Link to="/employee/import/batches/$id" params={{ id: batchId }}>
                        Buka batch
                    </Link>
                </Button>
            ) : (
                <ImportStepUpload onUploaded={onUploaded} />
            )}
        </div>
    );
}
