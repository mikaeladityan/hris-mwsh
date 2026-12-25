package permohonan

import (
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/rbac"
	platformsettings "github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/settings"
)

// RegisterCatalog adds the three workflow processes of the form kinds to the registry (BR2, settings/delta-time-off.md
// §4). Each process allows `ATASAN` and has no first steps: the catalog sync writes the process row with allows_atasan
// true and no version, and the command `migrate seed-atasan` writes the first version (plan N5, T89). The HR step key is
// the one key that a version of these processes may name, so the step editor offers it and nothing else.
func RegisterCatalog(reg *platformsettings.Registry) error {
	processes := []platformsettings.Process{
		{Key: processTimeOff, Name: "Persetujuan permohonan cuti"},
		{Key: processDayChange, Name: "Persetujuan permohonan tukar hari"},
		{Key: processAttendance, Name: "Persetujuan permohonan koreksi absensi"},
	}
	for _, p := range processes {
		p.ApproverPermissions = []string{rbac.PermohonanHrStepApprove}
		p.AllowsAtasan = true
		if err := reg.AddProcess(p); err != nil {
			return err
		}
	}
	return nil
}
