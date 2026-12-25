package app

import (
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/overtime"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/activity"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/deps"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/plannedwork"
	platformsettings "github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/settings"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/timeoffports"
)

// newOvertimeService gives overtime its dependencies (plan T67). creditor is the CompCreditor of leave: an approved
// holiday work record credits compensation leave through it (BR13). The Notifier stays nil: overtime ships no production
// notifier, so the create writes no notice for the first approver (see the T67 report).
func newOvertimeService(d deps.Deps, reader *platformsettings.Reader, creditor timeoffports.CompCreditor) *overtime.Service {
	return overtime.NewService(overtime.ServiceConfig{
		Pool: d.Pool, Now: d.Now, Settings: reader,
		Planner:  plannedwork.NewReader(plannedwork.WithSettings(reader)),
		Activity: activity.New(d.Pool, d.Logger),
		Creditor: creditor,
	})
}
