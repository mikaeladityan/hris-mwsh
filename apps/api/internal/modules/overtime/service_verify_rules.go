package overtime

import (
	"encoding/hex"
	"strconv"
	"strings"
	"unicode/utf8"
)

// Pure rules of the HR verification of a realization (plan T58, docs/modules/overtime/flow.md §5 rule 3). They read no
// database and no clock.

// CodeVerifyAboveProposal is the 422 of a verified value above the proposal (BR8, AC11, AB3). The contract lists it.
const CodeVerifyAboveProposal = "VERIFY_ABOVE_PROPOSAL"

// autoVerifyReason is the text of a first verification that keeps the proposal and carries no reason (contract
// RequestOvertimeVerification). It is longer than the 10 characters that overtime_verifications_reason_length_check needs.
const autoVerifyReason = "Sesuai usulan"

// checkVerifiedMinutes allows only a value from 0 up to the proposal (BR8). The wire schema covers the lower bound for a
// request, and the service refuses it too, so a direct call never reaches the table CHECK and fails as 500 (D13,
// tobo-r1-s35-F1).
func checkVerifiedMinutes(verified, proposed int32) error {
	if verified < 0 {
		return fieldIssue("verified_minutes", "Menit terverifikasi tidak boleh negatif")
	}
	if verified > proposed {
		return ruleError(CodeVerifyAboveProposal, "Menit terverifikasi tidak boleh melebihi usulan")
	}
	return nil
}

// verifyReason returns the reason to store. The reason is required when the value differs from the proposal or when the
// row corrects an earlier revision, also for a value that returns to the proposal (AC26). A reason that is sent must have
// 10 to 1,000 characters in every case. A first verification at the proposal with no reason stores autoVerifyReason.
func verifyReason(verified, proposed, expectedRevision int32, reason string) (string, error) {
	reason = strings.TrimSpace(reason)
	required := verified != proposed || expectedRevision > 0
	if reason == "" {
		if required {
			return "", fieldIssue("reason", "Alasan wajib diisi")
		}
		return autoVerifyReason, nil
	}
	if n := utf8.RuneCountInString(reason); n < reasonMinRunes || n > reasonMaxRunes {
		return "", fieldIssue("reason", "Alasan harus 10 sampai 1.000 karakter")
	}
	return reason, nil
}

// verifyHash is the request hash stored with the verification row. It binds the target and the whole body, so the same
// key sent with another body or another realization never replays (S11). The hex text fits VARCHAR(128).
func verifyHash(realizationID string, verified int32, reason string, expectedRevision int32) string {
	return hex.EncodeToString(commandHash("VERIFY", realizationID, strconv.Itoa(int(verified)), strings.TrimSpace(reason), strconv.Itoa(int(expectedRevision))))
}
