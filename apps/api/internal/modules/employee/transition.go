package employee

import (
	"slices"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/employee/store"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/accountadmin"
)

// transitions is the state table of BR5. It is the only state rule in code (BR19). INACTIVE and CANCELLED
// have no entry: they are final (BR7).
var transitions = map[store.EmployeeStatus][]store.EmployeeStatus{
	store.EmployeeStatusDRAFT:         {store.EmployeeStatusPREONBOARDING, store.EmployeeStatusCANCELLED},
	store.EmployeeStatusPREONBOARDING: {store.EmployeeStatusACTIVE, store.EmployeeStatusCANCELLED},
	store.EmployeeStatusACTIVE:        {store.EmployeeStatusSUSPENDED, store.EmployeeStatusOFFBOARDING},
	store.EmployeeStatusSUSPENDED:     {store.EmployeeStatusACTIVE, store.EmployeeStatusOFFBOARDING},
	store.EmployeeStatusOFFBOARDING:   {store.EmployeeStatusINACTIVE},
}

func transitionAllowed(from, to store.EmployeeStatus) bool {
	return slices.Contains(transitions[from], to)
}

// accountEffect is what a state change does to the login account (BR12).
type accountEffect int

const (
	effectActivate accountEffect = iota // the account becomes ACTIVE; the password hash stays
	effectSuspend                       // the account becomes SUSPENDED and loses its sessions
	effectDelete                        // the account of a never-active employee goes away
	effectNone
)

// effectOf maps the target state to the account effect. A move to PRE_ONBOARDING leaves the account as it is.
func effectOf(to store.EmployeeStatus) accountEffect {
	switch to {
	case store.EmployeeStatusACTIVE:
		return effectActivate
	case store.EmployeeStatusSUSPENDED, store.EmployeeStatusOFFBOARDING, store.EmployeeStatusINACTIVE:
		return effectSuspend
	case store.EmployeeStatusCANCELLED:
		return effectDelete
	default:
		return effectNone
	}
}

// deletableAccountStatuses are the account states that CANCELLED may delete: a never-active account (BR12).
var deletableAccountStatuses = []accountadmin.Status{accountadmin.StatusPending}
