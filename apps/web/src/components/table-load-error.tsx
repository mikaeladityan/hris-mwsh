import { RouteError } from "@/components/route-error";

// In-table error state of a list screen (BR3, DS-M04, DS-W03). The header, the search field, and
// the filters stay outside this branch. `onRetry` is the `refetch` of the screen's own query hook.
// The text names the object and says what to do; it shows no server text and no error code.
export function TableLoadError({ object, onRetry }: { object: string; onRetry: () => void }) {
    return (
        <RouteError
            title="Gagal Memuat Data"
            error={new Error(`Gagal memuat data ${object}. Silakan coba lagi.`)}
            reset={onRetry}
        />
    );
}
