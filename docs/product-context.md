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

Codebase ini berasal dari snapshot ERP-FLAMBOYAN branch `staging` (2026-12-21).
Snapshot tersebut hanya membawa fondasi platform: login, RBAC, user management,
profil user, notifikasi, dan activity log. Semua modul transaksi ERP (forecast,
item, outlet, prodev, production, purchase, QC, supplier, warehouse, integration
API, OIDC/SSO provider) sudah dihapus.

Setiap perubahan yang menambah batas organisasi, kepemilikan data, atau isolasi
antar deployment harus mengunci model dan mekanisme otorisasinya dalam spec
tersendiri.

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
| Notifikasi | Pesan in-app per Account: judul, pesan, dan link opsional. |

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

### Target domains

- Modul inti SDM (data karyawan, struktur organisasi lanjutan, kontrak, cuti,
  absensi, payroll) belum ada. Rancang setiap modul lewat alur
  `docs/ai-development-flow.md` sebelum implementasi.
- Di luar scope (keputusan user, 2026-12-22):
  Integration API server-to-server dan SSO, baik HRIS sebagai identity
  provider maupun sebagai client SSO. Login hanya lewat modul `auth` HRIS.

Jangan mendeskripsikan domain target sebagai perilaku yang sudah tersedia
sampai spec, kontrak, implementasi, dan test-nya telah landed.

## Documentation Authority

- Dokumen ini berwenang atas identitas HRIS, vocabulary, domain boundary, dan
  batas klaim implemented versus target.
- `CLAUDE.md`, `AGENTS.md`, `docs/ai-development-flow.md`, dan
  `docs/conventions/` mendefinisikan workflow dan SOP teknis.
- Bila sebuah feature bertentangan dengan product context ini, perbarui dan
  setujui dokumen ini terlebih dahulu sebelum implementasi feature tersebut.
