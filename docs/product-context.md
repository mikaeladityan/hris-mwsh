# HRIS Product Context

Dokumen ini adalah konteks produk dan domain kanonis untuk HRIS. Baca sebelum
merancang, menspesifikasikan, merencanakan, atau mengimplementasikan perubahan
yang menyentuh domain produk. Konvensi teknis tetap menjadi otoritas untuk
detail implementasi. Dokumen ini menetapkan identitas produk, vocabulary, dan
batas domain yang harus dipertahankan.

## Product Identity And Deployment Scope

HRIS (Human Resource Information System) adalah platform pengelolaan data dan
proses SDM. Ia tidak memiliki organisasi, brand, atau tenant bawaan. Nama
organisasi pengguna adalah contoh deployment, bukan identitas produk, scope
otorisasi, atau data yang boleh di-hard-code.

Setiap perubahan yang menambah batas organisasi, kepemilikan data, atau isolasi
antar deployment harus mengunci model dan mekanisme otorisasinya dalam spec
tersendiri. ADR 0035 sudah mengunci scope perusahaan di dalam satu deployment:
perusahaan adalah tingkat struktur organisasi, bukan tenant. Isolasi antar
deployment tetap belum dirancang.

## Domain Vocabulary

| Term | Meaning |
| --- | --- |
| HRIS | Platform produk SDM yang didefinisikan dokumen ini. |
| Deployment / organization | Instalasi atau organisasi yang menggunakan HRIS; bukan brand atau tenant bawaan aplikasi. |
| Account | Kredensial login (email, password, status) yang terikat ke satu Role. |
| User | Profil orang yang memakai Account: nama, foto, telepon, alamat, tanda tangan. |
| Divisi (Division) | Unit organisasi dalam pohon divisi (`parent_id`). |
| Posisi (Position) | Tingkat jabatan dengan `rank`; bisa lintas divisi. |
| Jabatan (Role) | Pasangan unik Divisi + Posisi yang memegang daftar permission key. |
| Permission key | Kunci akses statis dari katalog `packages/contract/permissions.yaml`; generator membuat konstanta Go dan TypeScript darinya. |
| BFF (backend for frontend) | Server TanStack Start di `apps/web`. Hanya BFF yang memanggil API Go; browser tidak pernah memanggil API langsung. |
| Server function | Fungsi TanStack Start yang berjalan di server BFF. Komponen memanggilnya untuk membaca atau mengubah data. |
| Session cookie | Cookie `__Host-hris_session` (HttpOnly) yang hanya membawa ID sesi acak. Token API tersimpan di Redis, tidak di browser. |
| Act-as | Sesi ketika satu Account bertindak sebagai Account lain dalam divisi yang diizinkan (`ActAsGrantDivision`). |
| Activity log | Jejak audit aktivitas user (CREATE, UPDATE, DELETE, CLEAN, LOGIN, LOGOUT). |
| Pola Kerja (work pattern) | Jam kerja mingguan bernama dan berversi: tetap, fleksibel, atau shift. Dipakai banyak karyawan lewat Penetapan Pola (`schedule`). |
| Jadwal Mingguan (roster) | Grid karyawan × hari milik satu lokasi per periode. Sel berisi shift, libur, atau Tempat Kerja (WFO/WFA). Alur: Konsep, Diajukan, Disetujui, Terkunci (`schedule`). Istilah kode: roster. |
| Siklus (cycle) | Templat N minggu yang berulang dan mengisi Jadwal Mingguan. Perubahan jadwal tetap lewat persetujuan Jadwal Mingguan (`schedule`). |
| Tempat Kerja (work mode) | Rencana tempat kerja satu hari: WFO (kantor) atau WFA (di luar kantor). Beda dari Mode Kerja karyawan, yaitu data `work_arrangement` pada penempatan. |
| Area WFA | Daftar Data Master untuk batas lokasi hari WFA. Hanya referensi di jadwal; absensi memakainya nanti (`schedule`). |
| Notifikasi | Pesan in-app per Account: judul, pesan, dan link opsional. |
| Web Push | Pesan yang dikirim ke perangkat Account lewat layanan push browser. Pelengkap Notifikasi in-app: baris Notifikasi tetap ada, apa pun hasil push. |
| Subscription (Web Push) | Pendaftaran satu browser untuk satu Account agar menerima Web Push. Satu endpoint punya satu pemilik. Satu Account memegang paling banyak 3 Subscription. |
| Jam tenang (Quiet hours) | Jendela harian yang diatur satu Parameter global (`notification.quiet_hours`: aktif, mulai, selesai, zona waktu). Web Push yang jatuh di jendela ditunda sampai jendela selesai, atau tidak dikirim bila selesainya melewati batas waktu pengiriman. Baris Notifikasi in-app tidak berubah. |
| Perusahaan (Company) | Badan hukum di dalam satu deployment. Satu tingkat struktur organisasi, bukan tenant (ADR 0035). |
| Daftar akses perusahaan (Company access list) | Perusahaan yang datanya boleh dibaca dan diubah oleh satu Account. Key `company:access:all` memberi semua perusahaan. |
| Lokasi (Location) | Tempat kerja satu perusahaan, dengan jenis lokasi dan zona waktu IANA. |
| Tipe karyawan (Employee type) | Item daftar referensi yang mengelompokkan karyawan, misalnya tetap atau kontrak. |
| Parameter | Nilai bisnis yang dibaca kode fitur lewat key; didefinisikan di katalog Settings. |
| Katalog (Catalog) | Daftar parameter: key, modul pemilik, tipe nilai, satuan, batas, tanda sensitif, dan level scope yang boleh. |
| Scope | Level dan target tempat sebuah nilai berlaku: global, perusahaan, lokasi, divisi, posisi, tipe karyawan, atau karyawan. |
| Versi (Version) | Satu nilai parameter pada satu scope untuk periode `[berlaku mulai, berlaku sampai)`. |
| Tanggal bisnis (Business date) | Tanggal lokal transaksi yang dikirim pemanggil ke reader Settings. |
| Pending change | Usulan versi parameter sensitif, workflow, atau template yang menunggu approval. |
| Maker, checker | Aktor yang mengusulkan perubahan, dan aktor lain yang menyetujui atau menolaknya. |
| Workflow | Daftar langkah approval berversi: aturan penyetuju, kondisi, batas waktu, dan tujuan eskalasi. |
| Template | Teks berversi satu jenis (jenis pertama: teks notifikasi) dengan placeholder bernama. |
| Daftar referensi (Reference list) | Jenis daftar generik yang didaftarkan modul; item-nya punya kode, nama, status aktif, dan urutan. |

Tambahkan istilah domain SDM (karyawan, kontrak, cuti, absensi, payroll, dan
lainnya) ke tabel ini saat modulnya dirancang.

## Domain Boundaries And Source Of Truth

Kontrak wire lintas backend dan frontend berada di `packages/contract`
(`@hris/contract`): spesifikasi OpenAPI dan katalog permission. Generator membuat
tipe Go dan TypeScript dari kontrak itu. API Go di `apps/api` adalah pemilik
akses database dan business mutation. Frontend TanStack Start di `apps/web`
adalah BFF: server function memanggil API Go dengan tipe dari kontrak, tanpa
mirror wire schema lokal. `packages/shared` hanya menyimpan Zod schema untuk
form dan filter URL.

## Authorization And Audit Boundary

Permission registry, route guard, service guard, dan frontend gating harus
selalu mengikuti kontrak RBAC yang berlaku. Frontend guard adalah kontrol
pengalaman pengguna. Backend tetap otoritatif untuk autentikasi, otorisasi,
dan business mutation. Perubahan akses harus mempertimbangkan RBAC, route,
service, dan activity log yang relevan. Activity log tidak menggantikan
pemeriksaan permission atau validasi business rule.

## Implementation Status

### Implemented domains

- `auth`: login, refresh token rotation, logout, pencabutan sesi
  (`docs/modules/auth/`).
- `rbac`: divisi, posisi, jabatan, permission, assign account
  (`docs/modules/rbac/`).
- `user`: user management dan act-as grant; `master/user` untuk selector user.
- `me`: profil, password, foto, alamat, tanda tangan, notifikasi, act-as
  (`docs/modules/act-as/`, `docs/modules/notification/`).
- `activity-log`: daftar dan pembersihan log aktivitas
  (`docs/modules/activity-log/`).
- `settings`: parameter bisnis berversi per scope, maker–checker, workflow
  approval, template, master data (perusahaan, lokasi, daftar referensi), dan
  daftar akses perusahaan per Account (`docs/modules/settings/`, ADR 0035,
  ADR 0036). Katalog produksi masih kosong; modul fitur mendaftarkan
  parameternya sendiri.

### Target domains

- Modul inti SDM (data karyawan, struktur organisasi lanjutan, kontrak, cuti,
  absensi, payroll) belum ada. Rancang setiap modul lewat alur
  `docs/ai-development-flow.md` sebelum implementasi.
- Di luar scope (keputusan user, 2026-12-22):
  Integration API server-to-server dan SSO, baik HRIS sebagai identity
  provider maupun sebagai client SSO. Login hanya lewat modul `auth` HRIS.
- Di luar scope (keputusan user, 2026-12-22):
  Service desk (tiket IT), karena deployment sudah memakai aplikasi tersendiri
  untuk tiket. HRIS tidak punya modul `ticket`.

Jangan mendeskripsikan domain target sebagai perilaku yang sudah tersedia
sampai spec, kontrak, implementasi, dan test-nya telah landed.

## Legacy HRIS Reference

HRIS menggantikan sebuah sistem HRIS lama (legacy HRIS). Legacy HRIS adalah acuan
untuk aturan bisnis, keputusan desain, dan daftar fitur. Keputusan user, 2026-12-23.

- Setiap aturan repo ini tetap berlaku: `AGENTS.md`, invarian keamanan, flow, dan RBAC.
  Dokumen legacy hanya memberi masukan bisnis.
- Setiap konflik antara legacy dan repo diputus user per modul. Agent tidak memilih sendiri.
- Fitur legacy yang tidak dipakai di produk ini dihapus atau ditandai deprecated.
  Fitur itu tetap dipertahankan bila baik dan bisa dibangun.
- Tulis sumber sebagai "legacy HRIS PRD §N" atau "legacy decision <ID>".
  Jangan tulis URL repositori. Jangan salin teks legacy apa adanya.
- Discovery membaca bagian legacy dari modul sebelum desain (L591).
- Catatan keputusan per modul: `docs/prd/legacy-alignment.md`.

## Documentation Authority

- Dokumen ini berwenang atas identitas HRIS, vocabulary, domain boundary, dan
  batas klaim implemented versus target.
- `CLAUDE.md`, `AGENTS.md`, `docs/ai-development-flow.md`, dan
  `docs/conventions/` mendefinisikan workflow dan SOP teknis.
- Bila sebuah feature bertentangan dengan product context ini, perbarui dan
  setujui dokumen ini terlebih dahulu sebelum implementasi feature tersebut.
