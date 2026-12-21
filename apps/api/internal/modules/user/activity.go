package user

import (
	"context"
	"log/slog"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/user/store"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/auth"
)

// logLimit is the width of logging_activities.description. A longer text is cut (BR12).
const logLimit = 255

// describe returns the stored description. In an act-as session the entry names the real actor and the
// description starts with the account acted as. The prefix comes first, so a long text loses its end.
func describe(user auth.User, description string) string {
	if user.Act != nil {
		description = "[act-as " + user.Email + "] " + description
	}
	runes := []rune(description)
	if len(runes) > logLimit {
		return string(runes[:logLimit-3]) + "..."
	}
	return description
}

// logActivity writes one activity log entry for the request user. It is fail-safe: a failure goes to the
// log and never breaks the request.
func logActivity(ctx context.Context, db store.DBTX, user auth.User, activity store.LogActivities, description string) {
	email := user.Email
	if user.Act != nil {
		email = user.Act.Email
	}
	err := store.New(db).InsertActivity(ctx, store.InsertActivityParams{Email: email, Activity: activity, Description: describe(user, description)})
	if err != nil {
		slog.ErrorContext(ctx, "failed to write activity log", "error", err.Error(), "email", email, "activity", string(activity))
	}
}
