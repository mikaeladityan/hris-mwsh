// UI text of the page "Perapian Nama" (docs/modules/employee/ui.md → Name tidy-up page). Indonesian (FU08).

export const NAME_TIDY_TITLE = "Aturan Perapian Nama";

export const NAME_TIDY_INFO =
    "Nama dirapikan saat disimpan: spasi berlebih dihapus dan huruf awal tiap kata menjadi kapital. Aturan ini berlaku untuk nama karyawan, nama panggilan, tempat lahir, nama akun, dan nama posisi. Nama yang sudah tersimpan berubah hanya saat nama itu disimpan lagi.";

export const NAME_TIDY_WORDS_HELP = "Kata yang selalu ditulis persis seperti di daftar ini, misalnya bin, SE, atau McDonald.";
export const NAME_TIDY_WORDS_NOTE =
    "Kata bertitik dan kata kapital pendek (jika ada kata lain di luar daftar yang memakai huruf kecil) tetap ditulis seperti diketik, dan menang atas daftar ini. Contoh: Ahmad AL Faruq tetap AL meski daftar memuat al. bin AL menjadi bin al, dan a PT menjadi A Pt, karena kata di luar daftar harus punya huruf kecil yang tetap kecil setelah dirapikan.";
export const NAME_TIDY_LIMIT_HELP =
    "Kata kapital sepanjang ini atau lebih pendek tetap kapital jika ada kata di luar daftar yang punya huruf kecil yang tetap kecil setelah dirapikan, misalnya Budi PT tetap Budi PT, tetapi a PT menjadi A Pt. Isi 0 untuk mematikan.";

export const NAME_TIDY_SUMMARY_EMPTY = "Aturan belum diatur. Menyimpan nama gagal sampai aturan diisi.";
export const NAME_TIDY_SUMMARY_INVALID = "Nilai tersimpan tidak valid. Menyimpan nama gagal sampai aturan diperbaiki.";
export const NAME_TIDY_SUMMARY_ERROR = "Aturan perapian nama gagal dimuat.";
export const NAME_TIDY_FORM_ERROR = "Form gagal dimuat.";
export const NAME_TIDY_REFRESH_ERROR = "Data terbaru gagal dimuat. Form tetap menampilkan data terakhir.";
export const NAME_TIDY_FORBIDDEN = "Anda tidak punya akses untuk mengubah aturan perapian nama.";
export const NAME_TIDY_CONFLICT = "Data berubah saat Anda menyimpan. Periksa nilai terbaru, lalu coba lagi.";
export const NAME_TIDY_SAVE_FAILED = "Aturan perapian nama gagal disimpan. Coba lagi.";

export const NEXT_NONE = "Tidak ada versi terjadwal";
export const NEXT_UNKNOWN = "Tanggal tidak dapat ditentukan";
