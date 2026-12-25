package services

import (
	"context"
	"errors"
	"net/url"
	"slices"
	"strings"
	"time"

	"magpie/internal/clients"
	"magpie/internal/database/models"
	"magpie/internal/domain"
	"magpie/internal/events"
	"magpie/internal/repositories"

	"github.com/bwees/gusset/apperr"
)

const (
	maskedSuffix   = "…"
	schemeSuffix   = "://"
	maxLabelLength = 60
)

// TestMessage is what Send test delivers.
var TestMessage = clients.NotificationMessage{
	Title: "Magpie test notification",
	Body:  "This URL works. It gets the events you ticked for it.",
}

// NotificationURL is one of a user's external URLs as its owner sees it: the URL itself is masked.
type NotificationURL struct {
	ID         string
	Label      string
	Masked     string
	Kinds      []string
	CreatedAt  time.Time
	LastSentAt *time.Time
	LastError  string
}

// NewNotificationURL is a URL to add. Nil Kinds means the role's default kinds; an empty list means none.
type NewNotificationURL struct {
	Label string
	URL   string
	Kinds []string
}

// NotificationURLChange edits a URL. Nil fields stay as they are.
type NotificationURLChange struct {
	Label *string
	Kinds []string
}

// notify writes the in-app notifications an event causes, announces each one to its user, and queues
// one send per subscribed external URL.
func (s *ActivityService) notify(ctx context.Context, ev event) error {
	build, ok := noticeBuilders[ev.Type()]
	if !ok {
		return nil
	}
	notices, err := build(ctx, lookup{s: s}, ev.Message)
	if err != nil {
		return err
	}
	for _, n := range notices {
		spec, ok := kindSpecOf(n.Kind)
		if !ok {
			continue
		}
		if !spec.OptIn && !n.ExternalOnly {
			if err := s.notifyInApp(ctx, ev, n); err != nil {
				return err
			}
		}
		if err := s.queueSends(ctx, n, spec); err != nil {
			return err
		}
	}
	return nil
}

func (s *ActivityService) recipients(ctx context.Context, n notice) ([]domain.User, error) {
	if n.To == toAdmins {
		return s.users.Admins(ctx)
	}
	user, err := s.users.User(ctx, n.User)
	switch {
	case errors.Is(err, apperr.ErrNotFound):
		return nil, nil
	case err != nil:
		return nil, err
	case user.Disabled:
		return nil, nil
	}
	return []domain.User{user}, nil
}

// wants reports whether the user gets the notice. A user who sees only their own titles gets a notice
// about a Title only when it is in their library.
func (s *ActivityService) wants(ctx context.Context, user domain.User, n notice) (bool, error) {
	if !user.OnlyOwnTitles || n.About == nil {
		return true, nil
	}
	owners, err := s.requests.Owners(ctx, *n.About)
	return slices.Contains(owners, user.ID), err
}

type notificationID string

func (s *ActivityService) notifyInApp(ctx context.Context, ev event, n notice) error {
	recipients, err := s.recipients(ctx, n)
	if err != nil {
		return err
	}
	var key attentionKey
	if n.Attention != nil {
		key = *n.Attention
	}
	for _, user := range recipients {
		wanted, err := s.wants(ctx, user, n)
		if err != nil {
			return err
		}
		if !wanted {
			continue
		}
		row := models.NotificationRow{
			ID: string(domain.NewID[notificationID]()), UserID: string(user.ID), EventID: ev.ID, Kind: n.Kind,
			Title: n.Title, Body: n.Body, Link: n.Link, CreatedAt: ev.At,
			AttentionKind: key.Kind, AttentionRef: key.Ref,
		}
		if err := s.activity.AddNotification(ctx, &row); err != nil {
			return err
		}
		err = s.events.Publish(ctx, events.NotificationCreated{
			Notification: row.ID, User: user.ID, Kind: n.Kind, Title: n.Title, Link: n.Link,
		})
		if err != nil {
			return err
		}
	}
	return nil
}

// queueSends queues one send per URL subscribed to the notice's kind whose owner may get it: admins get
// every kind, requesters only their own requester-scoped notices.
func (s *ActivityService) queueSends(ctx context.Context, n notice, spec KindSpec) error {
	rows, err := s.activity.UrlsSubscribedTo(ctx, n.Kind)
	if err != nil || len(rows) == 0 {
		return err
	}
	owners, err := s.owners(ctx, rows)
	if err != nil {
		return err
	}
	message := s.external(n)
	for _, row := range rows {
		owner, ok := owners[domain.UserID(row.UserID)]
		if !ok || owner.Disabled {
			continue
		}
		own := n.To == toUser && n.User == owner.ID
		if !owner.IsAdmin() && (spec.Scope != domain.ScopeRequester || !own) {
			continue
		}
		wanted, err := s.wants(ctx, owner, n)
		if err != nil {
			return err
		}
		if !wanted {
			continue
		}
		if err := s.jobs.Enqueue(ctx, SendNotification{URL: row.ID, Kind: n.Kind, Message: message}); err != nil {
			return err
		}
	}
	return nil
}

func (s *ActivityService) owners(ctx context.Context, rows []models.NotificationURLRow) (map[domain.UserID]domain.User, error) {
	var ids []domain.UserID
	for _, row := range rows {
		if id := domain.UserID(row.UserID); !slices.Contains(ids, id) {
			ids = append(ids, id)
		}
	}
	users, err := s.users.Users(ctx, ids)
	if err != nil {
		return nil, err
	}
	owners := make(map[domain.UserID]domain.User, len(users))
	for _, user := range users {
		owners[user.ID] = user
	}
	return owners, nil
}

// external is the notice as an external message, linking to MAGPIE_BASE_URL when it is set.
func (s *ActivityService) external(n notice) clients.NotificationMessage {
	m := clients.NotificationMessage{Title: n.Title, Body: n.Body}
	if s.baseURL.Host != "" && n.Link != "" {
		m.Link = s.baseURL.JoinPath(n.Link).String()
	}
	return m
}

// Notifications returns the user's in-app notifications and how many are unread.
func (s *ActivityService) Notifications(ctx context.Context, user domain.UserID, unreadOnly bool, p domain.Page) ([]domain.Notification, int, error) {
	notifications, err := s.activity.Notifications(ctx, user, unreadOnly, p)
	if err != nil {
		return nil, 0, err
	}
	unread, err := s.activity.UnreadCount(ctx, user)
	return notifications, unread, err
}

func (s *ActivityService) MarkRead(ctx context.Context, user domain.UserID, id string) error {
	return s.activity.MarkRead(ctx, user, id, s.clock.Now())
}

func (s *ActivityService) MarkAllRead(ctx context.Context, user domain.UserID) error {
	return s.activity.MarkAllRead(ctx, user, s.clock.Now())
}

// PruneNotifications deletes in-app notifications older than the retention setting.
func (s *ActivityService) PruneNotifications(ctx context.Context) error {
	days, err := notificationRetentionDays.Get(ctx, s.settings)
	if err != nil {
		return err
	}
	return s.activity.PruneNotifications(ctx, s.clock.Now().AddDate(0, 0, -days))
}

func (s *ActivityService) NotificationURLs(ctx context.Context, viewer domain.Principal) ([]NotificationURL, error) {
	rows, err := s.activity.NotificationURLs(ctx, viewer.User)
	if err != nil {
		return nil, err
	}
	return repositories.Convert(rows, notificationURLOf)
}

func (s *ActivityService) AddNotificationURL(ctx context.Context, viewer domain.Principal, in NewNotificationURL) (NotificationURL, error) {
	raw := strings.TrimSpace(in.URL)
	if err := s.sender.Validate(raw); err != nil {
		return NotificationURL{}, err
	}
	requested := in.Kinds
	if requested == nil {
		requested = defaultKinds(viewer.Admin)
	}
	kinds, err := allowedKinds(viewer, requested)
	if err != nil {
		return NotificationURL{}, err
	}
	row := models.NotificationURLRow{
		ID: string(domain.NewID[notificationURLID]()), UserID: string(viewer.User), URL: raw,
		Label: labelOr(in.Label, raw), CreatedAt: s.clock.Now().UTC(),
	}
	if err := row.SetKinds(kinds); err != nil {
		return NotificationURL{}, err
	}
	if err := s.activity.AddNotificationURL(ctx, &row, domain.MaxNotificationURLs); err != nil {
		return NotificationURL{}, err
	}
	return notificationURLOf(row)
}

type notificationURLID string

func (s *ActivityService) UpdateNotificationURL(ctx context.Context, viewer domain.Principal, id string, change NotificationURLChange) (NotificationURL, error) {
	row, err := s.ownURL(ctx, viewer, id)
	if err != nil {
		return NotificationURL{}, err
	}
	if change.Label != nil {
		row.Label = labelOr(*change.Label, row.URL)
	}
	if change.Kinds != nil {
		kinds, err := allowedKinds(viewer, change.Kinds)
		if err != nil {
			return NotificationURL{}, err
		}
		if err := row.SetKinds(kinds); err != nil {
			return NotificationURL{}, err
		}
	}
	if err := s.activity.SaveNotificationURL(ctx, &row); err != nil {
		return NotificationURL{}, err
	}
	return notificationURLOf(row)
}

func (s *ActivityService) DeleteNotificationURL(ctx context.Context, viewer domain.Principal, id string) error {
	if _, err := s.ownURL(ctx, viewer, id); err != nil {
		return err
	}
	return s.activity.DeleteNotificationURL(ctx, id)
}

// TestNotificationURL sends a test message now and records the outcome on the URL.
func (s *ActivityService) TestNotificationURL(ctx context.Context, viewer domain.Principal, id string) error {
	row, err := s.ownURL(ctx, viewer, id)
	if err != nil {
		return err
	}
	err = s.send(ctx, row, TestMessage)
	if known, ok := errors.AsType[*apperr.Error](err); ok {
		return known.With("%s", err) // the client sees only the text of the known error, without the cause
	}
	return err
}

// send delivers a message now and records the outcome on the URL.
func (s *ActivityService) send(ctx context.Context, row models.NotificationURLRow, m clients.NotificationMessage) error {
	sendErr := s.sender.Send(ctx, row.URL, m)
	if sendErr == nil {
		return s.activity.RecordSent(ctx, row.ID, s.clock.Now())
	}
	if err := s.activity.RecordFailure(ctx, row.ID, sendErr.Error()); err != nil {
		return err
	}
	return sendErr
}

// ownURL returns the viewer's URL. Someone else's URL is ErrURLNotFound, as if it didn't exist.
func (s *ActivityService) ownURL(ctx context.Context, viewer domain.Principal, id string) (models.NotificationURLRow, error) {
	row, err := s.activity.NotificationURL(ctx, id)
	if err == nil && row.UserID != string(viewer.User) {
		return models.NotificationURLRow{}, domain.ErrURLNotFound
	}
	return row, err
}

// allowedKinds dedupes kinds into catalogue order, or fails with ErrKindNotAllowed if the viewer's role
// may not subscribe to one of them.
func allowedKinds(viewer domain.Principal, kinds []string) ([]string, error) {
	for _, kind := range kinds {
		if !mayHold(viewer.Admin, kind) {
			return nil, domain.ErrKindNotAllowed
		}
	}
	allowed := []string{}
	for _, spec := range KindSpecs {
		if slices.Contains(kinds, spec.Kind) {
			allowed = append(allowed, spec.Kind)
		}
	}
	return allowed, nil
}

// labelOr is the trimmed label, or the URL's service name when it is blank.
func labelOr(label, raw string) string {
	label = strings.TrimSpace(label)
	if label == "" {
		scheme, _, _ := strings.Cut(raw, schemeSuffix)
		label = capitalize(scheme)
	}
	if runes := []rune(label); len(runes) > maxLabelLength {
		label = string(runes[:maxLabelLength])
	}
	return label
}

// activityMask shows only the URL's scheme and host, which is enough to tell URLs apart without their tokens.
func activityMask(raw string) string {
	parsed, err := url.Parse(raw)
	if err != nil || parsed.Scheme == "" {
		return maskedSuffix
	}
	return parsed.Scheme + schemeSuffix + parsed.Hostname() + maskedSuffix
}

func notificationURLOf(row models.NotificationURLRow) (NotificationURL, error) {
	kinds, err := row.KindList()
	return NotificationURL{
		ID: row.ID, Label: row.Label, Masked: activityMask(row.URL), Kinds: kinds,
		CreatedAt: row.CreatedAt, LastSentAt: row.LastSentAt, LastError: row.LastError,
	}, err
}
