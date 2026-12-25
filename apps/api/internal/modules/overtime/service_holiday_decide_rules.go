package overtime

import (
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/httpx"
)

// Pure rules of the holiday work decision (plan T88, docs/modules/overtime/flow.md §6 rule 5). They read no database and no
// clock.

// The decisions of the wire (contract OvertimeHolidayDecision) and the statuses that they write.
const (
	HolidayApprove = "APPROVE"
	HolidayRefuse  = "REFUSE"

	holidayProposed = "PROPOSED"
	holidayApproved = "APPROVED"
	holidayRefused  = "REFUSED"
)

// Machine codes of the holiday work decision (docs/modules/overtime/api.md → Error cases). The contract lists all three.
const (
	// CodeStaleProposal is the 409 of an expected_proposal_revision that is not the current one (BR11).
	CodeStaleProposal = "STALE_PROPOSAL"
	// CodeRealizationPending is the 409 of a record that is not ready (BR11, AC30).
	CodeRealizationPending = "REALIZATION_PENDING"
	// CodeCreditFailed is the 409 of a failed CompCreditor call. The record stays PROPOSED (BR13, AC16).
	CodeCreditFailed = "CREDIT_FAILED"
)

// refuseNoteMinRunes is the lower bound of a REFUSE note (contract RequestOvertimeHolidayDecision). The upper bound is
// noteMaxRunes, which the decision of a step shares.
const refuseNoteMinRunes = 10

// creditSource is the Source of the CreditInput: the pair with the record id is the idempotency reference of leave.
const creditSource = "OVERTIME"

// holidayDecisionNote validates the note and returns the text to store. An APPROVE note is optional: a blank one stores
// none (an empty result). A REFUSE note has 10 to 500 characters. An unknown decision is a 422.
func holidayDecisionNote(decision, note string) (string, error) {
	note = strings.TrimSpace(note)
	n := utf8.RuneCountInString(note)
	switch decision {
	case HolidayApprove:
		if n > noteMaxRunes {
			return "", fieldIssue("note", "Catatan paling banyak 500 karakter")
		}
	case HolidayRefuse:
		if n < refuseNoteMinRunes || n > noteMaxRunes {
			return "", fieldIssue("note", "Alasan penolakan harus 10 sampai 500 karakter")
		}
	default:
		return "", fieldIssue("decision", "Keputusan tidak dikenal")
	}
	return note, nil
}

// checkHolidaySelfDecision lets HR decide any record but the own one (AB2). Admin may decide the own record (AC17). An
// account with no employee owns no record.
func checkHolidaySelfDecision(actor Actor, recordEmployeeID string) error {
	if actor.IsAdmin || actor.EmployeeID == "" || actor.EmployeeID != recordEmployeeID {
		return nil
	}
	return httpx.Forbidden("Anda tidak dapat memutuskan hari libur kerja milik sendiri", CodeSelfDecision)
}

// holidayDecisionHash binds the target and the whole body (S11). The note is trimmed first, so a space does not change it.
func holidayDecisionHash(recordID, decision, note string, expectedRevision int32) []byte {
	return commandHash(OperationHolidayWorkDecision, recordID, decision, strings.TrimSpace(note), strconv.Itoa(int(expectedRevision)))
}
