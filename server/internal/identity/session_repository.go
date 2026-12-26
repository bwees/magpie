package identity

import (
	"context"
	"errors"
	"time"

	"magpie/internal/domain"
	"magpie/internal/platform/db"

	"github.com/bwees/gusset/apperr"
	"github.com/bwees/gusset/session"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// SessionWriteWait bounds how long a request waits for the writer to save that its session is in use. A busy
// writer skips the write, and a later request tries again.
const SessionWriteWait = 500 * time.Millisecond

// Session is one device that is signed in.
type Session struct {
	session.Fields
	UserID    domain.UserID
	User      userRow `json:"-"`
	UserAgent string
}

func (Session) TableName() string { return "identity_sessions" }

const (
	byTokenHash      = "token_hash = ?"
	byTokenHashes    = "token_hash IN ?"
	byUserID         = "user_id = ?"
	byOtherTokenHash = "token_hash <> ?"
	byAge            = "used_at < ? OR started_at < ?"
)

// SessionRepository is the store of gusset's sessions.
type SessionRepository struct {
	db *db.DB
}

var _ session.Store[Session] = (*SessionRepository)(nil)

func NewSessionRepository(d *db.DB) *SessionRepository {
	return &SessionRepository{db: d}
}

func (r *SessionRepository) Create(ctx context.Context, s *Session) error {
	return r.write(ctx, func(tx *gorm.DB) *gorm.DB { return tx.Omit(clause.Associations).Create(s) })
}

func (r *SessionRepository) ByTokenHash(ctx context.Context, hash string) (*Session, error) {
	var s Session
	err := r.db.Conn(ctx).InnerJoins("User").Where(byTokenHash, hash).Take(&s).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, apperr.ErrNotFound
	}
	return &s, err
}

func (r *SessionRepository) Touch(ctx context.Context, hash string, usedAt time.Time) error {
	ctx, cancel := context.WithTimeout(ctx, SessionWriteWait)
	defer cancel()
	return r.write(ctx, func(tx *gorm.DB) *gorm.DB {
		return tx.Model(&Session{}).Where(byTokenHash, hash).Update("used_at", usedAt)
	})
}

func (r *SessionRepository) Delete(ctx context.Context, sessions ...*Session) error {
	hashes := make([]string, 0, len(sessions))
	for _, s := range sessions {
		hashes = append(hashes, s.TokenHash)
	}
	return r.write(ctx, func(tx *gorm.DB) *gorm.DB { return tx.Where(byTokenHashes, hashes).Delete(&Session{}) })
}

func (r *SessionRepository) DeleteOld(ctx context.Context, usedAt, startedAt time.Time) error {
	return r.write(ctx, func(tx *gorm.DB) *gorm.DB { return tx.Where(byAge, usedAt, startedAt).Delete(&Session{}) })
}

// ofUser returns the sessions of the user, without the one with the hash except.
func (r *SessionRepository) ofUser(ctx context.Context, user domain.UserID, except string) ([]*Session, error) {
	var sessions []*Session
	err := r.db.Conn(ctx).Where(byUserID, user).Where(byOtherTokenHash, except).Find(&sessions).Error
	return sessions, err
}

func (r *SessionRepository) write(ctx context.Context, query func(tx *gorm.DB) *gorm.DB) error {
	return r.db.Write(ctx, func(ctx context.Context) error { return query(r.db.Conn(ctx)).Error })
}
