package announcement

// Machine codes of the 409 and 422 answers of docs/modules/announcement/api.md → Error cases. The services build
// the *httpx.AppError values (T12 to T14); the codes live here so each code has one spelling.
const (
	CodeNotDraft            = "NOT_DRAFT"
	CodeAudienceLocked      = "AUDIENCE_LOCKED"
	CodeDraftExists         = "DRAFT_EXISTS"
	CodeNoPublishedVersion  = "NO_PUBLISHED_VERSION"
	CodeInvalidTransition   = "INVALID_TRANSITION"
	CodeIdempotencyConflict = "IDEMPOTENCY_CONFLICT"
	CodeNoRecipients        = "NO_RECIPIENTS"
	CodeAudienceTooLarge    = "AUDIENCE_TOO_LARGE"
)
