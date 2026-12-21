# HRIS API Documentation Contract

Dokumen ini adalah indeks dan aturan minimum untuk dokumentasi kontrak API
HRIS. Ia melengkapi lifecycle canonical di [`docs/ai-development-flow.md`](../../../docs/ai-development-flow.md)
dan tidak menggantikan source code atau schema yang dapat dieksekusi.

## Kapan dokumentasi scope wajib dibuat

Buat atau perbarui dokumentasi ketika sebuah scope:

- menambah atau mengubah endpoint, permission, DTO, error, state transition,
  atau model database;
- menjadi handoff antara backend dan frontend; atau

Gunakan struktur berikut:

```text
apps/api/docs/
├── README.md
├── CONVENTIONS.md
├── ERROR_HANDLING.md
├── AUTH.md
├── DATABASE.md
├── application/<module>/<scope>/README.md
└── application/<module>/<scope>/frontend-integration.md
```

Nama folder mengikuti module dan scope aktual di
`apps/api/src/modules/application/`. Dokumentasi bersifat ERP-neutral; nama
deployment, organisasi, atau pelanggan bukan bagian dari kontrak API.

## Source-of-truth hierarchy

Urutan authority, dari paling kuat:

1. source code berjalan dan test yang lulus;
2. shared Zod schema/DTO di `packages/shared/`;
3. Prisma schema dan migration;
4. dokumen scope di direktori ini;
5. PRD, business flow, dan catatan desain.

Jika dokumen berbeda dengan source yang terverifikasi, tandai mismatch,
perbaiki dokumen pada commit yang sama dengan perubahan kontrak, dan jangan
mengarang field atau endpoint. Nilai yang belum bisa diverifikasi ditulis
`TBD <!-- verify -->`.

## Contract-first handoff

Shared contract harus selesai dan memiliki evidence sebelum consumer backend
atau frontend dibangun. Backend dan frontend boleh berjalan paralel setelah
handoff tersebut; frontend tidak menunggu service backend atau API yang sedang
berjalan.

Setiap scope README wajib memuat:

- owner dan status dokumen (`Draft`, `Active`, atau `Deprecated`);
- boundary scope dan fitur yang termasuk/tidak termasuk;
- diagram arsitektur atau alur;
- referensi source schema secara verbatim untuk DTO utama;
- endpoint, permission, status code, error, database/index, dan test evidence;
- checklist perubahan dan cross-link ke dokumen frontend.

`frontend-integration.md` wajib memuat lokasi shared schema, tabel endpoint,
hanya handoff service/query/hook yang benar-benar ada, edge cases, serta
menyatakan bahwa JSX, styling, dan test frontend berada di dokumentasi
feature masing-masing.

## Global contracts

- [API conventions](./CONVENTIONS.md)
- [Error handling](./ERROR_HANDLING.md)
- [Authentication and permissions](./AUTH.md)
- [Database guidance](./DATABASE.md)
- [Module-documentation skill](../../../.agents/skills/module-documentation/SKILL.md)

## Pilot scope

Contoh scope yang sudah memiliki kontrak:

- [RBAC backend contract](./application/rbac/README.md)
- [User backend contract](./application/user/README.md)

## Review checklist

- [ ] Path dan method cocok dengan route aktual.
- [ ] Permission dan status code diverifikasi dari middleware/controller.
- [ ] Request/response merujuk schema `@hris/shared` yang aktual.
- [ ] Error dan optimistic-lock behavior dicatat tanpa asumsi baru.
- [ ] Test path dan command verification dicantumkan.
- [ ] `bun run check:workflow` dan validasi JSON lulus.
