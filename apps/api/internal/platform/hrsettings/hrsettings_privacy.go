package hrsettings

import (
	"encoding/json"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/rbac"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/settings"
)

// The privacy-notice keys. Each is declared in registerPrivacy.
var (
	// KeyPrivacyMaterialCategories is {"codes": [...]}: the change categories that make a version material
	// (privacy-notice BR6). Each code is an active item of the list kind privacy_change_category.
	KeyPrivacyMaterialCategories = settings.NewKey("privacy_notice.material_categories")
	// KeyPrivacyAckGraceDays is D: the days after publication in which an older acknowledgement still counts
	// (privacy-notice BR11).
	KeyPrivacyAckGraceDays = settings.NewKey("privacy_notice.ack_grace_days")
)

// Process and template keys of the privacy-notice module.
const (
	// ProcessPrivacyNoticePublication is the review chain of a version before its publication (privacy-notice BR3).
	ProcessPrivacyNoticePublication = "privacy_notice.publication"

	// TemplatePrivacySubmitted tells the holders of a step that a version waits (privacy-notice BR17).
	TemplatePrivacySubmitted = "privacy_notice.submitted"
	// TemplatePrivacyStepDecided tells the holders of the next step that a step approved (privacy-notice BR17).
	TemplatePrivacyStepDecided = "privacy_notice.step_decided"
	// TemplatePrivacyRejected tells the author that a step rejected the version (privacy-notice BR17).
	TemplatePrivacyRejected = "privacy_notice.rejected"
	// TemplatePrivacyPublished tells the author and the audience that a version is published (privacy-notice BR16, BR17).
	TemplatePrivacyPublished = "privacy_notice.published"
	// TemplatePrivacyStepEscalated tells the escalation target that a step passed its time limit (privacy-notice BR17).
	TemplatePrivacyStepEscalated = "privacy_notice.step_escalated"
)

// privacyStepTimeLimitHours is the time limit of each seeded step: three days.
const privacyStepTimeLimitHours = 72

// registerPrivacy adds the two parameters, the workflow process, and the notification templates of the
// privacy-notice module. The three first steps follow the order security, legal, then approval; the holders of
// `company:access:all` take over each step after its time limit.
func registerPrivacy(reg *settings.Registry) error {
	global := []settings.ScopeLevel{settings.LevelGlobal}
	params := []settings.Parameter{
		{
			Key:         KeyPrivacyMaterialCategories,
			OwnerModule: "privacy-notice",
			Name:        "Kategori perubahan material aviso privasi",
			Description: "Kode kategori perubahan yang membuat versi aviso privasi menjadi material dan wajib diakui ulang. Setiap kode adalah butir aktif daftar kategori perubahan privasi.",
			ValueType:   settings.ValueObject,
			ValueSchema: json.RawMessage(`{"type":"object","required":["codes"],"additionalProperties":false,` +
				`"properties":{"codes":{"type":"array","uniqueItems":true,"items":{"type":"string","minLength":1,"maxLength":50}}}}`),
			// The first five seed categories of 00017 (settings README → Delta; privacy-notice Q-ARC4: not sensitive).
			FirstValue:  json.RawMessage(`{"codes":["NEW_DATA_CATEGORY","NEW_PURPOSE","NEW_RECIPIENT","LONGER_RETENTION","NEW_COLLECT_METHOD"]}`),
			ScopeLevels: global,
		},
		{
			Key:         KeyPrivacyAckGraceDays,
			OwnerModule: "privacy-notice",
			Name:        "Masa tenggang pengakuan aviso privasi",
			Description: "Jumlah hari setelah penerbitan versi material saat pengakuan versi lama masih dianggap patuh. Nilai 0 berarti tidak ada masa tenggang.",
			ValueType:   settings.ValueInteger,
			Unit:        "days",
			ValueSchema: json.RawMessage(`{"type":"integer","minimum":0,"maximum":90}`),
			Limits:      json.RawMessage(`{"min":0,"max":90}`),
			FirstValue:  json.RawMessage(`0`),
			ScopeLevels: global,
		},
	}
	for _, p := range params {
		if err := reg.AddParameter(p); err != nil {
			return err
		}
	}

	if err := reg.AddProcess(settings.Process{
		Key:  ProcessPrivacyNoticePublication,
		Name: "Peninjauan dan penerbitan aviso privasi",
		ApproverPermissions: []string{
			rbac.PrivacyNoticeReviewSecurity, rbac.PrivacyNoticeReviewLegal, rbac.PrivacyNoticeApprove,
		},
		FirstSteps: []settings.FirstStep{
			{ApproverPermission: rbac.PrivacyNoticeReviewSecurity, EscalationPermission: rbac.CompanyAccessAll, TimeLimitHours: privacyStepTimeLimitHours},
			{ApproverPermission: rbac.PrivacyNoticeReviewLegal, EscalationPermission: rbac.CompanyAccessAll, TimeLimitHours: privacyStepTimeLimitHours},
			{ApproverPermission: rbac.PrivacyNoticeApprove, EscalationPermission: rbac.CompanyAccessAll, TimeLimitHours: privacyStepTimeLimitHours},
		},
	}); err != nil {
		return err
	}

	templates := []settings.Template{
		{
			Key:                 TemplatePrivacySubmitted,
			Name:                "Aviso privasi menunggu peninjauan",
			Kind:                settings.TemplateNotification,
			AllowedPlaceholders: []string{"maker_name", "subject", "step_order"},
			FirstTitle:          "Peninjauan aviso privasi menunggu: {subject}",
			FirstBody:           "{maker_name} mengajukan aviso privasi {subject}. Langkah {step_order} menunggu keputusan Anda.",
		},
		{
			Key:                 TemplatePrivacyStepDecided,
			Name:                "Langkah peninjauan aviso privasi sudah diputuskan",
			Kind:                settings.TemplateNotification,
			AllowedPlaceholders: []string{"checker_name", "subject", "step_order", "decision"},
			FirstTitle:          "Aviso privasi {decision}: {subject}",
			FirstBody:           "{checker_name} memutuskan langkah {step_order} aviso privasi {subject}. Hasil: {decision}. Langkah berikutnya menunggu Anda.",
		},
		{
			Key:                 TemplatePrivacyRejected,
			Name:                "Aviso privasi ditolak",
			Kind:                settings.TemplateNotification,
			AllowedPlaceholders: []string{"checker_name", "subject", "step_order", "decision"},
			FirstTitle:          "Aviso privasi {decision}: {subject}",
			FirstBody:           "{checker_name} memutuskan langkah {step_order} aviso privasi {subject}. Hasil: {decision}. Perbaiki draf lalu ajukan lagi.",
		},
		{
			Key:                 TemplatePrivacyPublished,
			Name:                "Aviso privasi diterbitkan",
			Kind:                settings.TemplateNotification,
			AllowedPlaceholders: []string{"subject"},
			FirstTitle:          "Aviso privasi baru: {subject}",
			FirstBody:           "Aviso privasi {subject} sudah diterbitkan. Buka halaman Pemberitahuan Privasi untuk membaca dan mengakuinya.",
		},
		{
			Key:                 TemplatePrivacyStepEscalated,
			Name:                "Langkah peninjauan aviso privasi melewati batas waktu",
			Kind:                settings.TemplateNotification,
			AllowedPlaceholders: []string{"maker_name", "subject", "step_order"},
			FirstTitle:          "Peninjauan aviso privasi terlambat: {subject}",
			FirstBody:           "Langkah {step_order} aviso privasi {subject} dari {maker_name} melewati batas waktu. Anda dapat memutuskannya.",
		},
	}
	for _, tpl := range templates {
		if err := reg.AddTemplate(tpl); err != nil {
			return err
		}
	}
	return nil
}
