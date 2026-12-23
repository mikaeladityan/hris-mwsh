package importrun

import "github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/auth"

// ActorEmails splits a request user into the two emails that an import job args carries: the real actor, and the
// account that an act-as session acts as ("" outside act-as). The row stamp uses the real actor (S10).
func ActorEmails(user auth.User) (actor, target string) {
	if user.Act != nil {
		return user.Act.Email, user.Email
	}
	return user.Email, ""
}

// ActorUser is the user that the job puts in its context for the activity line, from the two emails of
// ActorEmails. An empty target (no act-as, or a job that an older version queued) gives a plain user.
func ActorUser(id, actorEmail, targetEmail string) auth.User {
	if targetEmail == "" {
		return auth.User{ID: id, Email: actorEmail}
	}
	return auth.User{ID: id, Email: targetEmail, Act: &auth.Actor{Email: actorEmail}}
}
