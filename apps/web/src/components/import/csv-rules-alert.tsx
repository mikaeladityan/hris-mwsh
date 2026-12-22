import { Alert, AlertDescription, AlertTitle } from "@/components/ui/alert";

export function CsvRulesAlert() {
    return (
        <Alert className="border-info/25 bg-info/10 text-info">
            <AlertTitle>Aturan berkas CSV</AlertTitle>
            <AlertDescription>
                <ul className="list-disc pl-4">
                    <li>Pemisah kolom: koma (,) atau titik koma (;).</li>
                    <li>Desimal: koma atau titik, contoh 1,5 = 1.5.</li>
                    <li>Tanpa pemisah ribuan: tulis 10000.</li>
                    <li>1,500 atau 10.000 ditolak karena ambigu. Tulis 1500 atau 1,5.</li>
                    <li>Simpan dari Excel atau Google Sheets sebagai CSV, bukan .xlsx.</li>
                </ul>
            </AlertDescription>
        </Alert>
    );
}
