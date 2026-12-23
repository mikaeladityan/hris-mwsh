package announcement

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/announcement/store"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/activity"
)

// Expire ends a PUBLISHED version now (api.md #11, BR12): status EXPIRED and `ended_at` set. The expiry job makes the
// same transition (T22); the conditional UPDATE gives one effect when both run together (D12).
func (s *Service) Expire(ctx context.Context, announcementID string, number int, key string) (DraftRef, error) {
	return s.endTransition(ctx, announcementID, number, key, endStep{
		action: actionExpire, from: store.AnnouncementVersionStatusPUBLISHED, to: store.AnnouncementVersionStatusEXPIRED,
		log: "Pengumuman %s versi %d diakhiri sekarang",
	})
}

// Archive moves an EXPIRED version to ARCHIVED (api.md #12, BR12). The recipients and the acknowledgements stay:
// archiving hides the announcement from the lists only (AC22).
func (s *Service) Archive(ctx context.Context, announcementID string, number int, key string) (DraftRef, error) {
	return s.endTransition(ctx, announcementID, number, key, endStep{
		action: actionArchive, from: store.AnnouncementVersionStatusEXPIRED, to: store.AnnouncementVersionStatusARCHIVED,
		log: "Pengumuman %s versi %d diarsipkan",
	})
}

// endStep is one of the two idempotent transitions at the end of a version's life.
type endStep struct {
	action   string
	from, to store.AnnouncementVersionStatus
	log      string
}

func (s *Service) endTransition(ctx context.Context, announcementID string, number int, key string, step endStep) (DraftRef, error) {
	user, err := requestUser(ctx)
	if err != nil {
		return DraftRef{}, err
	}
	scope, err := s.scopeOf(ctx, user)
	if err != nil {
		return DraftRef{}, err
	}
	req, err := newRequest(user.ID, key, step.action, transitionRequest{AnnouncementID: announcementID, Number: number})
	if err != nil {
		return DraftRef{}, err
	}

	var ref DraftRef
	err = s.inTx(ctx, func(tx pgx.Tx, q *store.Queries) error {
		stored, err := req.begin(ctx, q)
		if err != nil {
			return err
		}
		if _, err := lockAnnouncement(ctx, q, scope, announcementID); err != nil {
			return err
		}
		if stored != nil {
			ref, err = s.replay(ctx, q, stored)
			return err
		}
		version, err := versionByNumber(ctx, q, announcementID, number)
		if err != nil {
			return err
		}
		now := s.now()
		_, err = q.TransitionVersion(ctx, store.TransitionVersionParams{
			ToStatus: step.to, FromStatus: step.from, ID: version.ID, EndedAt: pgTimestamp(&now),
		})
		if errors.Is(err, pgx.ErrNoRows) {
			return invalidTransition()
		}
		if err != nil {
			return fmt.Errorf("transition version: %w", err)
		}
		if err := req.finish(ctx, q, announcementID, version.ID); err != nil {
			return err
		}
		ref = DraftRef{AnnouncementID: announcementID, VersionID: version.ID, Number: number}
		return s.logTx(ctx, tx, activity.Update, fmt.Sprintf(step.log, announcementID, number))
	})
	return ref, err
}
