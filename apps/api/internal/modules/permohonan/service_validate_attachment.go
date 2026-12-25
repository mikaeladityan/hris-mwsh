package permohonan

// The attachment check of a create request (BR13, AB8, skill file-upload). The size, the type, the magic bytes, and the
// count are checked before anything reaches storage. The store of the files is the create task (T84).

import (
	"net/http"
	"strings"
	"unicode"
)

const (
	// maxAttachmentBytes is the size limit of one file: 5 MiB (BR13). The table CHECK has the same number.
	maxAttachmentBytes = 5 << 20
	// maxAttachments is a code invariant against abuse (BR13): at most 3 files per request.
	maxAttachments = 3
	// maxAttachmentNameRunes is the CHECK of permohonan_attachments.name.
	maxAttachmentNameRunes = 120
	defaultAttachmentName  = "lampiran"
	// sniffBytes is how much of a file http.DetectContentType reads.
	sniffBytes = 512
)

// allowedAttachmentMime is the list of BR13: JPG, PNG, and PDF. The key is the type that the magic bytes give.
var allowedAttachmentMime = map[string]bool{
	"image/jpeg":      true,
	"image/png":       true,
	"application/pdf": true,
}

// attachmentInput is one uploaded file after the handler read it. The handler never trusts ContentType or Name.
type attachmentInput struct {
	Name        string
	ContentType string
	Data        []byte
}

// checkAttachments refuses a request with more than 3 files, an empty file, a file above 5 MiB (413), a type outside
// the list, and a declared type that the bytes do not confirm (S19).
func checkAttachments(files []attachmentInput) error {
	if len(files) > maxAttachments {
		return domainError(CodeAttachmentInvalid, "Maksimal 3 lampiran per pengajuan")
	}
	for _, f := range files {
		// The name here is the raw name of the multipart header. A path is abuse, not a name to repair (AB8, S19).
		if strings.ContainsAny(f.Name, `/\`) {
			return domainError(CodeAttachmentInvalid, "Nama lampiran tidak boleh memuat path")
		}
		if len(f.Data) > maxAttachmentBytes {
			return domainError(CodeFileTooLarge, "Ukuran lampiran maksimal 5 MB")
		}
		if len(f.Data) == 0 {
			return domainError(CodeAttachmentInvalid, "Lampiran kosong")
		}
		sniffed := f.Data
		if len(sniffed) > sniffBytes {
			sniffed = sniffed[:sniffBytes]
		}
		detected := http.DetectContentType(sniffed)
		if !allowedAttachmentMime[detected] || f.ContentType != detected {
			return domainError(CodeAttachmentInvalid, "Lampiran harus berupa JPG, PNG, atau PDF")
		}
	}
	return nil
}

// cleanAttachmentName keeps the base name of an uploaded file, drops control characters, and cuts it to the length of
// the column. A path in the name never reaches the database or the storage key (S19).
func cleanAttachmentName(raw string) string {
	if i := strings.LastIndexAny(raw, `/\`); i >= 0 {
		raw = raw[i+1:]
	}
	raw = strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return -1
		}
		return r
	}, raw)
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return defaultAttachmentName
	}
	if runes := []rune(raw); len(runes) > maxAttachmentNameRunes {
		raw = string(runes[:maxAttachmentNameRunes])
	}
	return raw
}
