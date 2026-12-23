package attendance

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/attendanceports"
	dbstore "github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/db/store"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/plannedwork"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/privacynotice"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/settings"
)

type fakePlanned struct{}

func (fakePlanned) ResolveWork(context.Context, plannedwork.DBTX, string, time.Time) (plannedwork.Answer, error) {
	return plannedwork.Answer{}, nil
}

func (fakePlanned) NextPlannedStart(context.Context, plannedwork.DBTX, string, time.Time) (time.Time, bool, error) {
	return time.Time{}, false, nil
}

type fakePrivacy struct{}

func (fakePrivacy) Status(context.Context, dbstore.DBTX, string, time.Time) (privacynotice.Status, error) {
	return privacynotice.Status{Compliant: true}, nil
}

type fakePlacementSource struct{}

func (fakePlacementSource) EffectivePlacement(context.Context, dbstore.DBTX, string, time.Time) (settings.Placement, bool, error) {
	return settings.Placement{}, false, nil
}

func fullServices() Services {
	return Services{
		Settings:  settings.NewReader(),
		Planned:   fakePlanned{},
		Privacy:   fakePrivacy{},
		Placement: fakePlacementSource{},
		Ports: Ports{
			Overtime:     attendanceports.NoOvertimeOrders{},
			OpenRequests: attendanceports.NoOpenRequests{},
			Opener:       attendanceports.NoRequestOpener{},
		},
	}
}

// D8: the privacy gate has no default. A wiring that omits the reader must fail at start, never fall back to "not
// required" (flow.md → Cross-module calls).
func TestServicesRefuseAMissingDependency(t *testing.T) {
	if err := fullServices().validate(); err != nil {
		t.Fatalf("a full wiring is refused: %v", err)
	}
	cases := map[string]func(*Services){
		"privacy reader":        func(s *Services) { s.Privacy = nil },
		"placement source":      func(s *Services) { s.Placement = nil },
		"planned-work reader":   func(s *Services) { s.Planned = nil },
		"settings reader":       func(s *Services) { s.Settings = nil },
		"overtime order reader": func(s *Services) { s.Ports.Overtime = nil },
		"open request reader":   func(s *Services) { s.Ports.OpenRequests = nil },
		"request opener":        func(s *Services) { s.Ports.Opener = nil },
	}
	for name, remove := range cases {
		s := fullServices()
		remove(&s)
		err := s.validate()
		if err == nil || !strings.Contains(err.Error(), name) {
			t.Errorf("missing %s: err = %v, want an error that names it", name, err)
		}
	}
}
