# Review: settings — DESIGN r1

Stage: DESIGN · Reviewer: codex:gpt-6-luna medium, `cli` row (`codex exec -s read-only`, Codex 0.179.0) · Reviewed commit: dc2aed0 · Date: 2026-12-22

Transport note: the roster names `orca`, but an Orca reviewer cut the `worker_done` body on 2026-12-10
(`docs/testing/agent-transport-probes.md`). This review uses the `cli` reviewer row (L526).

## Slice A reply (requirements and screens)

```text
Verdict: REVISE  
Summary: [Certain] Ada temuan tingkat tinggi: slice menyatakan ADR 0035 diterima dan memerlukan scope perusahaan sebelum desain berikutnya, tetapi Settings masih memuat syarat yang belum diputuskan dan menetapkan izin yang tidak cocok dengan katalog saat ini. Cakupan review hanya sebagian karena instruksi membatasi pembacaan sekitar 150 baris per perintah, sementara beberapa berkas lebih panjang.

Findings:
- id: F1
  severity: high
  rule: S09
  path: docs/architecture/0035-company-access-scope.md:1-7
  evidence: ADR berstatus “Accepted” dan menyatakan menutup keputusan isolasi organisasi. Namun `docs/modules/settings/README.md` → Actors and permissions menyebut nama izin all-companies “set in design, Q10”, sementara aturan BR27 memakai izin tersebut untuk perubahan pada scope global, division, position, dan employee type. Mekanisme otorisasi penting ini belum terkunci konsisten.
  fix: Tetapkan nama dan semantik izin all-companies dalam ADR, lalu samakan Actors and permissions, BR27, serta tabel izin UI.
- id: F2
  severity: high
  rule: -
  path: docs/modules/settings/ui.md:67-70
  evidence: Sidebar dan layar mengandalkan `settings:read`, `master-data:manage`, dan `company:access:all`, tetapi `packages/contract/permissions.yaml:6` dan seterusnya hanya mencantumkan `system:settings:manage` serta `system:account:assign`; izin baru belum ada di katalog yang diperiksa.
  fix: Tandai kebutuhan izin sebagai rencana yang menunggu perubahan kontrak, dan pastikan rencana desain mencakup definisi serta dependensi izinnya sebelum layar diimplementasikan.
- id: F3
  severity: medium
  rule: -
  path: docs/modules/settings/README.md:1-8
  evidence: README menyatakan status `planned (plan pending)` dan `Plans: pending`, tetapi juga menyebut `docs/modules/settings/ui.md` sebagai file yang “comes first” serta mengklaim keputusan dan scope yang bergantung pada ADR 0035 berstatus diterima. Urutan gerbang dan status artefak desain tidak jelas.
  fix: Nyatakan status dan gerbang dokumen secara konsisten, termasuk apakah desain ini menunggu persetujuan ADR atau plan.

Coverage: AGENTS.md dan product context (skim); README Settings (bagian awal, Actors and permissions, Vocabulary, Scope, Business rules, Abuse cases, Coverage, Clarifications); UI Settings (bagian awal, screen decisions, flow, screen matrix, elements hingga detail parameter); UI RBAC; ADR 0035; permissions.yaml; account-assign-picker.tsx.  
Limitations: Tidak memeriksa penuh README atau UI Settings, dan belum membaca seluruh daftar sumber yang diwajibkan, termasuk `sidebar.config.ts`, route `system-settings.tsx`, komponen `role-account-section.tsx`, `docs/modules/act-as/ui.md`, floorplans, object-and-form, backend/frontend rule catalogs, bagian Screen Patterns/DS-xxx, dan baris PRD yang diminta. Karena itu pemeriksaan lengkap atas kecocokan sumber, AC, sel izin, integritas, serta OWASP belum dilakukan.```

### Dispositions

- F1 accepted. `README.md` → Actors and permissions still said "name set in design". Fixed: `company:access:all` (D1). ADR 0035 already named the key.
- F2 rejected. The new keys are planned contract changes (`api.md` → Contract changes). Module docs describe the target before the contract lock; `permissions.yaml` changes in the contract task.
- F3 rejected. `planned (plan pending)` is the module-documentation status before a plan exists. ADR 0035 is a prerequisite of the design, and it is accepted.

## Slice B reply (API, data, flows)

```text
Verdict: BLOCKED
Summary: [Certain] Saya belum menyelesaikan pemeriksaan slice dan sumber yang diwajibkan. Tidak ada temuan yang dapat saya laporkan dengan bukti setelah memeriksa seluruh cakupan.

Findings:
- id: F1
  severity: high
  rule: -
  path: -
  evidence: Pemeriksaan terhenti setelah membaca `AGENTS.md`, `docs/product-context.md`, dan bagian awal `docs/modules/settings/api.md`; berkas slice lain dan sumber kode belum diperiksa.
  fix: Lanjutkan pemeriksaan perintah baca-saja untuk seluruh berkas slice dan sumber yang tercantum, lalu laporkan semua temuan yang didukung bukti.

Coverage: Hanya `AGENTS.md`, `docs/product-context.md`, dan `docs/modules/settings/api.md` baris 1–150.
Limitations: Belum memeriksa data, flow, ADR 0036, bagian README dan UI yang ditentukan, katalog aturan, maupun sumber API dan database.```

### Disposition

BLOCKED counts as unread. The reviewer stopped after three files. Cause on the author side: the spec
asked for 150-line reads over 15 files at effort medium. Round 2 uses smaller slices and requires every
listed file before the reply.

## Candidate lessons

- A medium-effort Codex reviewer stopped after three files and answered BLOCKED with no finding.
  Candidate: give a DESIGN slice at most 5 doc files and require a read of each before the reply.
