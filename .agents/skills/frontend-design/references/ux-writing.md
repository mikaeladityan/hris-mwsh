# UX writing — Indonesian UI text

UI text is Indonesian (FU08, DS-T03). Identifiers, code, and docs stay English. These rules adapt
the Fiori writing principles to Indonesian. A row marked **HRIS** is a project decision where the
Fiori rule does not transfer. Binding rules: `docs/DESIGN.md` → DS-W01–W11. The glossary of UI
terms is in `docs/DESIGN.md` → Glossary (UI terms).

## Word choice (DS-W06–W11)

Run this check on every string before you commit it:

1. Is every word Indonesian, or a glossary loanword? Label "Kata Sandi", message "kata sandi saat ini salah", not "Password" (W06; casing DS-W02).
2. Does the glossary have a term for this meaning? Use it: "Akun" for the login record,
   "Pengguna" for the profile of the person who uses an Akun, "Karyawan" for the HR record
   (not the same thing), "Hak Akses", "Unggah", "Ubah". Keep Jabatan
   (Divisi + Posisi pair) apart from Posisi (level) (W07).
3. Does the text show a developer word (field, endpoint, payload, ID, status code)? Replace it
   with the business word (W08).
4. Does the message name the object and the failed action? "Alamat tidak dapat disimpan. Coba
   lagi." — not "Terjadi kesalahan." (W09).
5. Is each sentence short, direct, and without "Silakan" or "Mohon"? "Isi email." (W10)
6. Does the same event read the same on every screen? Title "Hapus Divisi", toast "Divisi
   dihapus": the success toast is the object plus the passive verb of the title. An error is
   "Jabatan tidak dapat dihapus. Tambah Penempatan baru untuk Karyawan yang memakai Jabatan ini dahulu."
   (W11, W03, W09).

Spelling: follow EYD V (Badan Bahasa, 2022) and look a doubtful word up in KBBI Daring before
you add it to the glossary.

## Principles

- Use the terms of `docs/product-context.md` and the feature `labels.ts`. One term has one meaning.
- Name the real business object: "pengajuan cuti", "jenis cuti". Never "data" or "item" alone.
- Write a message as one full string. Never join fragments. Variables hold only ids, values, names.
- Write one message per case. Do not reuse one generic message for several causes.
- State the fix, not only the problem. Never blame the user.
- Write short, active sentences. No slang, humor, or exclamation marks.
- Use the direct command form. Never use "Mohon" or "Silakan" (DS-W10; existing uses are listed in Known Deviations).
- Keep abbreviations to the domain terms users already know (NIK, BPJS, PPh 21). Never "Qty" or "Jml".
- Leave room for longer text. Never size a control to the exact width of its label.
- When you port UI text from an old commit, check every string against DS-W first (L161).

## Casing and punctuation

| Text | Casing | Punctuation |
|---|---|---|
| Page title, dialog title, section title, card title, tab | Title case: "Pengajuan Cuti" | No period, no colon |
| Button, menu item (navigation and action) | Title case: "Simpan Perubahan" | No period, hyphen, colon, or parentheses |
| Field label, column header | Title case in the source; the component applies the visual style | No colon, no asterisk typed by hand |
| Message, description, helper text, placeholder, empty state | Sentence case | Period on a full sentence only |
| Confirmation question | Sentence case: "Hapus Kontrak KTR-0012?" | Question mark |

- Title case keeps particles lowercase: di, ke, dari, dan, yang, untuk, dengan.
- **HRIS:** the documented label "Muat lagi" (FU04) keeps its casing.
- A count on a button goes in parentheses: "Hapus (3)". This is the only use of parentheses.
- Use an ellipsis only for wait text: "Menyimpan...", "Memuat...". Never on a button that opens a
  dialog and never in a placeholder.
- Replace a semicolon with two sentences.
- Put straight double quotes around a value the user typed or a quoted label. Do not quote ids.
- Avoid "&", "#", "<", ">", and "=" in text. "%" is allowed.

## Standard action labels

Use the label for its meaning only. Do not use two labels for one meaning.

| Label | Use when | Never confuse with |
|---|---|---|
| Buat | **HRIS:** the user starts a new document or process object: "Buat Pengajuan Cuti", "Buat API Key" | Tambah, Simpan |
| Tambah | **HRIS:** the user adds a master-data record, or puts an item or a line into a list: "Tambah Divisi", "Tambah Baris" | Buat |
| Simpan | The user saves changes to an existing object. A create form finishes with its create verb instead: "Tambah" or "Buat" | Buat, Tambah, Ajukan, Terapkan |
| Ajukan | The object enters an approval flow | Simpan, Kirim |
| Kirim | The system sends something to a person or another system | Ajukan |
| Kirim Ulang | The user sends the same save again, with the same key and payload, after an uncertain outcome (DS-M07) | Simpan, Kirim |
| Setujui / Tolak | The user grants or refuses an approval | Terima |
| Ubah | The user opens a saved object to change it: "Ubah Divisi". Its toast is "Divisi diubah" (DS-W11) | Update, Edit, Perbarui |
| Hapus | The action destroys a saved object | Keluarkan, Buang |
| Keluarkan | The action removes only a link, an assignment, or an unsaved line | Hapus |
| Buang | The action drops unsaved changes or a draft: "Buang Perubahan" | Hapus |
| Batal | The user stops a dialog or a function before it completes | Batalkan |
| Batalkan \<objek\> | The business object is cancelled: "Batalkan Pengajuan Cuti". Its confirmation pairs it with "Kembali", not "Batal" | Batal |
| Tutup | The user dismisses a message or a read-only dialog | Batal, OK |
| Salin | The user creates an object from an existing one | Duplikat |
| Lanjut / Kembali | Wizard steps. Add the target when it is unclear: "Lanjut ke Ringkasan" | — |
| Tinjau | The last wizard step before submit opens the summary | Lanjut |
| Selesai | The user completes a guided flow | OK |
| Terapkan | **HRIS:** the user applies filter or column settings, or confirms a line or sub-item that its parent form saves | Simpan |
| Muat lagi | The user loads the next rows of an infinite list | — |

- Start every action label with a verb.
- Do not use "OK", "Ya", or "Tidak" on a decision button. Name the action.
- Do not name a product on a button: "Ekspor CSV", not a spreadsheet brand.
- Every icon-only button has a verb-first `aria-label` and a `Tooltip` (DS-A03).
- Do not use a tooltip for an explanation or to expand an abbreviation.

## Titles

- A list page title is the plural business object: "Pengajuan Cuti". An analytic page uses a noun.
- The page title matches its sidebar entry.
- A new object without a name shows "\<Objek\> Baru" until it has one.
- A confirmation dialog asks the action as a question, in its title or its description (see
  Messages).
- A message dialog title is one of: "Kesalahan", "Peringatan", "Informasi".
- Do not repeat a section title in its subsection.
- A table title shows the object and the count: "Riwayat Kontrak (12)".

## Placeholders and helper text

- Add a placeholder only when it gives a hint: a sample value or the expected format.
- A placeholder never repeats or replaces the label. A search field is the exception.
- Use sentence case and no period. Use one placeholder style per page.
- Put a constraint the user must know before typing in helper text under the field, not in the
  placeholder. **HRIS:** the Fiori source does not cover helper text.

## Messages

| Message | Pattern | Example |
|---|---|---|
| Success toast | Object + passive verb, no period | "Pengajuan cuti dibuat", "Divisi ditambahkan", "Perubahan disimpan" |
| Required field | Label + "wajib diisi." | "Divisi wajib diisi." |
| Field error | How to fix it | "Isi jumlah lebih dari 0." |
| Page or dialog error | What happened. What to do. | "Pengajuan cuti tidak dapat disimpan. Periksa field yang ditandai." |
| Confirmation | Verb + object + id + "?" | "Hapus Kontrak KTR-0012?" |
| Bulk confirmation | Verb + count + object + "?" | "Hapus 3 kontrak yang dipilih?" |
| Warning with a decision | Consequence, then the question | "Sisa cuti menjadi minus. Lanjutkan pengajuan?" |
| Wait text | Verb with "me-" + ellipsis | "Menyimpan..." |
| Uncertain save (DS-M07) | Title, then what happened and what to do | "Status penyimpanan belum pasti" — "Server belum memberi jawaban yang dapat dibaca. Pilih Kirim Ulang untuk memastikan. Data tidak akan tersimpan dua kali." |
| Close while uncertain | Question, then the risk | "Tutup tanpa memastikan status?" — "Periksa daftar \<objek\> sebelum menyimpan lagi agar tidak ganda." |
| Saved, refresh failed (DS-M07) | Object + saved, then the failed load | "Pengajuan cuti tersimpan. Data terbaru gagal dimuat." with "Muat Ulang" |
| Session changed while uncertain | What happened. What to do. | "Sesi berubah. Muat ulang halaman." |

- Avoid "berhasil" in a success toast. The passive verb already says it. Existing uses are old debt.
- Never write "Apakah Anda yakin". Ask the action as the question.
- Confirmation buttons are "Batal" and the action verb: `[Batal] [Hapus]`. With `ConfirmDialog`,
  set `confirmLabel` to the verb alone: "Hapus", not "Ya, Hapus".
- Exception: a business cancellation uses `[Kembali] [Batalkan Pengajuan Cuti]`. "Batal" there would read
  as the action itself.
- Never show an error code, a stack trace, or a field name from the API in the short text (FS06).
- Never write "Input tidak valid". Say what a valid value is.
- A notification title stays under 40 characters and its text under 80. Treat this as a guide.

## Empty states

Every empty state has a headline, one short description, and an action when the user may act.

| Case | Headline | Description |
|---|---|---|
| No object yet | "Belum ada \<objek\>" | When objects appear, or the create action |
| No search or filter result | "\<Objek\> tidak ditemukan" | "Ubah pencarian atau filter." |
| Load error | "\<Objek\> tidak dapat dimuat" | The retry action |
| A filter must be set first | "Pilih \<filter\> untuk menampilkan \<objek\>" | Which filter to set, when the headline does not say it |

A route the user may not open is not an empty state. It shows "Akses Ditolak" through
`RouteError` (`frontend-ui` → States).

- The headline is one line in sentence case with no period.
- Never show a generic "Tidak ada data".
- **HRIS:** an empty table cell shows "—" (the existing convention). Never "N/A", "null", or "0" for
  a missing value.

## Numbers, dates, units

- Format every value with the helpers in `@/lib/utils` (FD08, L017).
  **HRIS:** the helpers own the currency display; the Fiori currency-code rule does not apply.
- Format dates with `date-fns` and the `id` locale (DS-T03).
- Indonesian has no plural form. Write the count before the noun: "3 kontrak".
- Never wrap or truncate a number or a button label.
- Wrap text the user must read. Truncate only secondary text, with the full text one step away.
