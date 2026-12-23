package importrun_test

import (
	"testing"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/auth"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/importrun"
)

func TestActorEmailsOfAnActAsUserNameTheRealActorAndTheTarget(t *testing.T) {
	user := auth.User{ID: "t1", Email: "target@example.test", Act: &auth.Actor{Email: "boss@example.test"}}

	actor, target := importrun.ActorEmails(user)

	if actor != "boss@example.test" || target != "target@example.test" {
		t.Fatalf("actor %q target %q", actor, target)
	}
	plain, none := importrun.ActorEmails(auth.User{ID: "u1", Email: "ana@example.test"})
	if plain != "ana@example.test" || none != "" {
		t.Fatalf("plain actor %q target %q", plain, none)
	}
}

func TestActorUserRestoresTheActAsIdentityOfTheJob(t *testing.T) {
	got := importrun.ActorUser("t1", "boss@example.test", "target@example.test")
	if got.ID != "t1" || got.Email != "target@example.test" || got.Act == nil || got.Act.Email != "boss@example.test" {
		t.Fatalf("act-as user = %+v", got)
	}
	// A job that an older version queued has no target email.
	old := importrun.ActorUser("u1", "ana@example.test", "")
	if old.Email != "ana@example.test" || old.Act != nil {
		t.Fatalf("plain user = %+v", old)
	}
}
