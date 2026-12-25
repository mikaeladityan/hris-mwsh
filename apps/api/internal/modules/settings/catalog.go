// Package settings is the Settings feature module. This file holds its catalog entries: the workflow
// process and the notification templates that the module needs itself (ADR 0036 §2). The 17 time off
// parameters of the categories Cuti, Permohonan, and Lembur are in catalog_time_off.go (plan T23,
// settings/delta-time-off.md §4). Each invariant of issue #11 stays in code and has no entry here (BR36).
package settings

import (
	platformsettings "github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/settings"
)

// Process and template keys of this module.
const (
	// ProcessChangeApproval is the workflow that every sensitive parameter change, workflow version,
	// and template version goes through (BR14, BR21).
	ProcessChangeApproval = "settings.change_approval"

	// TemplateChangePending tells the checkers of a step that a change waits (BR25).
	TemplateChangePending = "settings.change_pending"
	// TemplateChangeDecided tells the maker that a checker decided the change (BR25).
	TemplateChangeDecided = "settings.change_decided"
	// TemplateStepEscalated tells the escalation target that a step passed its time limit (BR23).
	TemplateStepEscalated = "settings.step_escalated"
)

// firstApprovalTimeLimitHours is the time limit of the seeded step: three days. An administrator
// changes it through a pending change.
const firstApprovalTimeLimitHours = 72

// RegisterCatalog adds the process, the templates, and the time off parameters of this module to the registry.
// The seeded workflow has one step: the holders of `settings:approve` decide, and the holders of
// `company:access:all` take over after the time limit (N4). Without this seed no change could be approved.
func RegisterCatalog(reg *platformsettings.Registry) error {
	process := platformsettings.Process{
		Key:                 ProcessChangeApproval,
		Name:                "Persetujuan perubahan pengaturan",
		ApproverPermissions: []string{"settings:approve"},
		FirstSteps: []platformsettings.FirstStep{{
			ApproverPermission:   "settings:approve",
			EscalationPermission: "company:access:all",
			TimeLimitHours:       firstApprovalTimeLimitHours,
		}},
	}
	if err := reg.AddProcess(process); err != nil {
		return err
	}

	templates := []platformsettings.Template{
		{
			Key:                 TemplateChangePending,
			Name:                "Perubahan menunggu persetujuan",
			Kind:                platformsettings.TemplateNotification,
			AllowedPlaceholders: []string{"maker_name", "subject"},
			FirstTitle:          "Persetujuan menunggu: {subject}",
			FirstBody:           "{maker_name} mengajukan perubahan {subject}. Buka halaman Persetujuan untuk memutuskan.",
		},
		{
			Key:                 TemplateChangeDecided,
			Name:                "Perubahan sudah diputuskan",
			Kind:                platformsettings.TemplateNotification,
			AllowedPlaceholders: []string{"checker_name", "subject", "decision"},
			FirstTitle:          "Perubahan {decision}: {subject}",
			FirstBody:           "{checker_name} memutuskan perubahan {subject} yang Anda ajukan. Hasil: {decision}.",
		},
		{
			Key:                 TemplateStepEscalated,
			Name:                "Langkah persetujuan melewati batas waktu",
			Kind:                platformsettings.TemplateNotification,
			AllowedPlaceholders: []string{"maker_name", "subject", "step_order"},
			FirstTitle:          "Persetujuan melewati batas waktu: {subject}",
			FirstBody:           "Langkah {step_order} dari perubahan {subject} oleh {maker_name} melewati batas waktu. Mohon putuskan sekarang.",
		},
	}
	for _, t := range templates {
		if err := reg.AddTemplate(t); err != nil {
			return err
		}
	}
	return registerTimeOffParameters(reg)
}
