package app

import (
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/leave"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/permohonan"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/approvalinbox"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/deps"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/placement"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/plannedwork"
	platformsettings "github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/settings"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/timeoffports"
)

// newPermohonanServices gives permohonan its dependencies (plan T66). The ports of leave come from the caller, so the API
// and the worker share one wiring. inbox and dayChange are nil in the worker: the jobs read neither.
func newPermohonanServices(ledger timeoffports.Ledger, types timeoffports.TypeReader, reader *platformsettings.Reader,
	inbox *approvalinbox.Registry, dayChange timeoffports.DayChangeApplier) permohonan.Services {
	return permohonan.Services{
		Types: types, Ledger: ledger,
		Work:      plannedwork.NewReader(plannedwork.WithSettings(reader)),
		Placement: placement.Source{}, Settings: reader,
		Inbox: inbox, DayChange: dayChange,
	}
}

// WorkerPermohonanPorts builds what cmd/worker needs from permohonan: the three ports that the attendance jobs read, and the
// ports of the expiry and escalation jobs. The ledger and the type reader are new objects on the worker pool, the same
// ones that the API builds (plan T66).
func WorkerPermohonanPorts(pool *pgxpool.Pool, d deps.Deps, reader *platformsettings.Reader, loc *time.Location) (permohonan.Ports, permohonan.JobPorts) {
	cfg := NewLeaveSettings(pool, reader)
	ledger := leave.NewLedger(cfg, time.Now, loc)
	services := newPermohonanServices(ledger, leave.NewTypes(cfg), reader, nil, nil)
	return permohonan.NewPorts(d, services), permohonan.JobPorts{Ledger: ledger, Placement: services.Placement, Settings: reader}
}
