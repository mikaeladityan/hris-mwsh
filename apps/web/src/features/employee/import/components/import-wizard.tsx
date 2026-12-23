import { useState } from "react";
import { Link, notFound } from "@tanstack/react-router";
import { ChevronLeft } from "lucide-react";
import { TableLoadError } from "@/components/table-load-error";
import { Button } from "@/components/ui/button";
import { Skeleton } from "@/components/ui/skeleton";
import { Stepper } from "@/components/ui/stepper";
import { ApiClientError } from "@/lib/api-error";
import { useImportBatch } from "../use.import";
import { ImportStepReview } from "./import-step-review";
import { ImportStepSubmit } from "./import-step-submit";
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
    /** The STAGED batch was cancelled: the route removes the batch id, so step 1 shows. */
    onRestart: () => void;
    /** Ajukan succeeded: the route opens the batch page. */
    onSubmitted: (batchId: string) => void;
};

/** Steps 2 and 3 read the batch. Only the uploader of a STAGED batch continues here; any other case is not-found (AC84). */
function ImportWizardBatch({ batchId, step, onStep, onRestart, onSubmitted }: Pick<ImportWizardProps, "onRestart" | "onSubmitted"> & { batchId: string; step: 2 | 3; onStep: (step: 2 | 3) => void }) {
    const batch = useImportBatch(batchId);
    if (batch.isError) {
        if (batch.error instanceof ApiClientError && batch.error.status === 404) throw notFound();
        return <TableLoadError object="batch impor" onRetry={() => void batch.refetch()} />;
    }
    if (!batch.data) {
        return (
            <div className="flex flex-col gap-4" aria-busy="true">
                <Skeleton className="h-8 w-72" />
                <Skeleton className="h-40 w-full" />
            </div>
        );
    }
    if (batch.data.status !== "STAGED" || !batch.data.uploaded_by_me) throw notFound();

    return step === 2 ? (
        <ImportStepReview batch={batch.data} onNext={() => onStep(3)} onRestart={onRestart} />
    ) : (
        <ImportStepSubmit batch={batch.data} onBack={() => onStep(2)} onSubmitted={onSubmitted} />
    );
}

/**
 * The import wizard (`employee/ui.md` → Import wizard `/employee/import`): a stand-alone page with three steps.
 * The step comes from the URL: no batch is step 1. A STAGED batch of the uploader opens step 2; step 3 is the summary.
 */
export function ImportWizard(props: ImportWizardProps) {
    // The key resets the step when the batch in the URL changes: a new batch always opens step 2.
    return <ImportWizardPage key={props.batchId ?? "new"} {...props} />;
}

function ImportWizardPage({ batchId, onUploaded, onRestart, onSubmitted }: ImportWizardProps) {
    const [step, setStep] = useState<2 | 3>(2);
    const current = batchId ? step - 1 : 0;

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
            <Stepper steps={IMPORT_STEPS} current={current} aria-label="Langkah impor" />
            {batchId ? (
                <ImportWizardBatch batchId={batchId} step={step} onStep={setStep} onRestart={onRestart} onSubmitted={onSubmitted} />
            ) : (
                <ImportStepUpload onUploaded={onUploaded} />
            )}
        </div>
    );
}
