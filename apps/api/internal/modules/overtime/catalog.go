package overtime

import (
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/rbac"
	platformsettings "github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/settings"
)

// RegisterCatalog adds the two workflow processes of the overtime order to the registry (BR2, settings/delta-time-off.md
// §4). Each process allows `ATASAN` and has no first steps: the catalog sync writes the process row with allows_atasan
// true and no version, and the command `migrate seed-atasan` writes the first version (plan N5, T89). The HR step key is
// the one key that a version of these processes may name.
func RegisterCatalog(reg *platformsettings.Registry) error {
	processes := []platformsettings.Process{
		{Key: ProcessOrder, Name: "Persetujuan perintah lembur"},
		{Key: ProcessOrderRestDay, Name: "Persetujuan perintah lembur hari libur"},
	}
	for _, p := range processes {
		p.ApproverPermissions = []string{rbac.OvertimeHrStepApprove}
		p.AllowsAtasan = true
		if err := reg.AddProcess(p); err != nil {
			return err
		}
	}
	return nil
}
