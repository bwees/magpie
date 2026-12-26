package repositories

import (
	"context"
	"time"

	"magpie/internal/database"
	"magpie/internal/database/models"
	"magpie/internal/domain"

	"github.com/bwees/gusset/session"
	"github.com/skudra-go/ant"
)

// SessionWriteWait bounds how long a request waits for the writer to save that its session is in use. A busy
// writer skips the write, and a later request tries again.
const SessionWriteWait = 500 * time.Millisecond

// SessionRepository is the store of gusset's sessions.
type SessionRepository struct {
	db *database.DB
}

var _ session.Store[models.Session] = (*SessionRepository)(nil)

func NewSessionRepository(d *database.DB) *SessionRepository {
	return &SessionRepository{db: d}
}

func (r *SessionRepository) Create(ctx context.Context, s *models.Session) error {
	return r.db.Write(ctx, func(ctx context.Context) error { return database.Tables(ctx, r.db).Sessions.InsertOnly(ctx, s) })
}

func (r *SessionRepository) ByTokenHash(ctx context.Context, hash string) (*models.Session, error) {
	s, err := one(database.Tables(ctx, r.db).Sessions.Where(ant.Eq(&models.Sessions.TokenHash, hash)).IncludeJoined(&models.Sessions.User).First(ctx))
	return &s, err
}

func (r *SessionRepository) Touch(ctx context.Context, hash string, usedAt time.Time) error {
	ctx, cancel := context.WithTimeout(ctx, SessionWriteWait)
	defer cancel()
	return r.db.Write(ctx, func(ctx context.Context) error {
		return only(database.Tables(ctx, r.db).Sessions.Where(ant.Eq(&models.Sessions.TokenHash, hash)).Update(ctx, ant.Set(&models.Sessions.UsedAt, usedAt)))
	})
}

func (r *SessionRepository) Delete(ctx context.Context, sessions ...*models.Session) error {
	hashes := make([]string, 0, len(sessions))
	for _, s := range sessions {
		hashes = append(hashes, s.TokenHash)
	}
	return r.delete(ctx, ant.In(&models.Sessions.TokenHash, hashes...))
}

func (r *SessionRepository) DeleteOld(ctx context.Context, usedAt, startedAt time.Time) error {
	return r.delete(ctx, ant.Or(ant.Lt(&models.Sessions.UsedAt, usedAt), ant.Lt(&models.Sessions.StartedAt, startedAt)))
}

// OfUser returns the sessions of the user, without the one with the hash except.
func (r *SessionRepository) OfUser(ctx context.Context, user domain.UserID, except string) ([]*models.Session, error) {
	return database.Tables(ctx, r.db).Sessions.Where(ant.Eq(&models.Sessions.UserID, user), ant.Ne(&models.Sessions.TokenHash, except)).All(ctx)
}

func (r *SessionRepository) delete(ctx context.Context, which ant.Cond) error {
	return r.db.Write(ctx, func(ctx context.Context) error {
		return only(database.Tables(ctx, r.db).Sessions.Where(which).Delete(ctx))
	})
}
