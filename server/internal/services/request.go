package services

import (
	"context"
	"errors"
	"slices"
	"time"

	"magpie/internal/clients"
	"magpie/internal/database/models"
	"magpie/internal/domain"
	"magpie/internal/events"
	"magpie/internal/repositories"

	"github.com/bwees/gusset/apperr"
	"github.com/skudra-go/ant"
)

// SpecialsSeason is season 0, which a whole-series request leaves unmonitored.
const SpecialsSeason = 0

// openStatuses are the statuses a request still covers its scope in: everything but DECLINED and FAILED.
var openStatuses = []domain.RequestStatus{domain.StatusPending, domain.StatusApproved, domain.StatusProcessing, domain.StatusPartiallyAvailable, domain.StatusAvailable}

// trackingStatuses are the approved statuses whose items follow the Title.
var trackingStatuses = []domain.RequestStatus{domain.StatusApproved, domain.StatusProcessing, domain.StatusPartiallyAvailable, domain.StatusAvailable}

// NewRequest is what a user asks for.
type NewRequest struct {
	Kind    domain.MediaKind
	Tmdb    domain.TmdbID
	Scope   string
	Seasons []int
}

// RequestView is a request as the HTTP layer shows it.
type RequestView struct {
	domain.Request
	RequesterName string
	DecidedBy     *domain.UserID
	DecidedAt     *time.Time
	DeclineReason string
	FailureReason string
}

// RequestQuery fields that are nil or empty don't filter.
type RequestQuery struct {
	Statuses  []domain.RequestStatus
	User      *domain.UserID
	Title     *domain.TitleID
	CountOnly bool
}

// RequestList holds the matching requests, their number, and how many of the viewer's requests are in each
// status regardless of the status filter.
type RequestList struct {
	Items  []RequestView
	Total  int
	Counts map[domain.RequestStatus]int
}

type RequestService struct {
	*Base
	jellyfin clients.JellyfinTags
}

func NewRequestService(base *Base, jellyfin clients.JellyfinTags) *RequestService {
	return &RequestService{Base: base, jellyfin: jellyfin}
}

// Create stores a request. Admins, users with the kind's auto-approve toggle, and users who ask for a scope
// that Catalog already monitors for someone else are approved at once; everyone else waits for an admin.
func (s *RequestService) Create(ctx context.Context, user domain.UserID, in NewRequest) (RequestView, error) {
	in, err := in.normalized()
	if err != nil {
		return RequestView{}, err
	}
	requester, err := s.users.User(ctx, user)
	if err != nil {
		return RequestView{}, err
	}
	monitored, err := s.monitoredTitle(ctx, in)
	if err != nil {
		return RequestView{}, err
	}
	profile, err := s.quality.DefaultProfile(ctx)
	if err != nil {
		return RequestView{}, err
	}

	now := s.clock.Now().UTC()
	row := models.RequestRow{
		ID:        domain.NewID[domain.RequestID](),
		UserID:    user,
		Kind:      in.Kind,
		TmdbID:    in.Tmdb,
		Scope:     in.Scope,
		Seasons:   ant.JSON[[]int]{V: in.Seasons},
		ProfileID: profile,
		Status:    domain.StatusPending,
		CreatedAt: now,
	}
	auto := monitored != nil || requester.IsAdmin() || autoApproves(requester.Permissions, in.Kind)
	if auto {
		row.Status, row.DecidedBy, row.DecidedAt = domain.StatusApproved, &user, &now
	}
	err = s.db.Write(ctx, func(ctx context.Context) error {
		if err := s.checkNotOwned(ctx, monitored, user); err != nil {
			return err
		}
		if err := s.checkNotRequested(ctx, user, in); err != nil {
			return err
		}
		if err := s.requests.Create(ctx, row); err != nil {
			return err
		}
		if auto {
			return s.publish(ctx, approved(row, user, true))
		}
		return s.publish(ctx, events.RequestCreated{Request: row.ID, User: user, Kind: in.Kind, Tmdb: in.Tmdb, Scope: in.Scope, Seasons: in.Seasons})
	})
	if err != nil {
		return RequestView{}, err
	}
	return s.view(ctx, row.ID)
}

func autoApproves(p domain.Permissions, kind domain.MediaKind) bool {
	if kind == domain.MediaKindMovie {
		return p.AutoApproveMovies
	}
	return p.AutoApproveTV
}

func (in NewRequest) normalized() (NewRequest, error) {
	if in.Tmdb <= 0 {
		return in, domain.ErrInvalidRequest.With("tmdbId must be positive")
	}
	switch {
	case in.Kind == domain.MediaKindMovie && in.Scope == domain.ScopeMovie && len(in.Seasons) == 0:
	case in.Kind == domain.MediaKindSeries && in.Scope == domain.ScopeAllSeasons && len(in.Seasons) == 0:
	case in.Kind == domain.MediaKindSeries && in.Scope == domain.ScopeSeasons && len(in.Seasons) > 0:
		if slices.ContainsFunc(in.Seasons, func(season int) bool { return season < 0 }) {
			return in, domain.ErrInvalidRequest.With("season numbers can't be negative")
		}
		in.Seasons = slices.Compact(slices.Sorted(slices.Values(in.Seasons)))
		return in, nil
	default:
		return in, domain.ErrInvalidRequest.With("a movie needs scope MOVIE; a series needs ALL_SEASONS, or SEASONS with seasons")
	}
	in.Seasons = []int{}
	return in, nil
}

// monitoredTitle returns the Title when Catalog already monitors the request's whole scope, else nil.
func (s *RequestService) monitoredTitle(ctx context.Context, in NewRequest) (*domain.TitleID, error) {
	title, err := s.catalog.TitleByTmdb(ctx, in.Kind, in.Tmdb)
	if errors.Is(err, apperr.ErrNotFound) {
		return nil, nil
	}
	if err != nil || !title.Monitored {
		return nil, err
	}
	if in.Kind == domain.MediaKindMovie {
		return &title.ID, nil
	}
	episodes, err := s.catalog.Episodes(ctx, title.ID)
	if err != nil {
		return nil, err
	}
	if in.Scope == domain.ScopeAllSeasons {
		regular := slices.DeleteFunc(episodes, func(e domain.Episode) bool { return e.Season == SpecialsSeason })
		if !title.MonitorFutureSeasons || !allMonitored(regular) {
			return nil, nil
		}
		return &title.ID, nil
	}
	for _, season := range in.Seasons {
		inSeason := slices.DeleteFunc(slices.Clone(episodes), func(e domain.Episode) bool { return e.Season != season })
		if !allMonitored(inSeason) {
			return nil, nil
		}
	}
	return &title.ID, nil
}

// checkNotOwned rejects a request for a monitored Title that is already in the user's library.
func (s *RequestService) checkNotOwned(ctx context.Context, monitored *domain.TitleID, user domain.UserID) error {
	if monitored == nil {
		return nil
	}
	owners, err := s.requests.Owners(ctx, *monitored)
	if err != nil {
		return err
	}
	if slices.Contains(owners, user) {
		return domain.ErrAlreadyMonitored
	}
	return nil
}

func allMonitored(episodes []domain.Episode) bool {
	return len(episodes) > 0 && !slices.ContainsFunc(episodes, func(e domain.Episode) bool { return !e.Monitored })
}

// checkNotRequested rejects a request that an open request of the same user already covers. A request
// whose Title was removed from Catalog is history and covers nothing.
func (s *RequestService) checkNotRequested(ctx context.Context, user domain.UserID, in NewRequest) error {
	candidates, err := s.requests.Requests(ctx, repositories.RequestFilter{Statuses: openStatuses, User: &user, Kind: &in.Kind, Tmdb: &in.Tmdb})
	if err != nil {
		return err
	}
	for _, c := range candidates {
		if !covers(c, in) {
			continue
		}
		gone, err := s.titleGone(ctx, c.TitleID)
		if err != nil {
			return err
		}
		if !gone {
			return domain.ErrAlreadyRequested
		}
	}
	return nil
}

func covers(existing models.RequestRow, in NewRequest) bool {
	switch existing.Scope {
	case domain.ScopeSeasons:
		return in.Scope == domain.ScopeSeasons && !slices.ContainsFunc(in.Seasons, func(season int) bool {
			return !slices.Contains(existing.Seasons.V, season)
		})
	default:
		return true
	}
}

func (s *RequestService) titleGone(ctx context.Context, title *domain.TitleID) (bool, error) {
	if title == nil {
		return false, nil
	}
	_, err := s.catalog.Title(ctx, *title)
	if errors.Is(err, apperr.ErrNotFound) {
		return true, nil
	}
	return false, err
}

// Approve approves a pending request with the given profile, or the default profile when nil.
func (s *RequestService) Approve(ctx context.Context, admin domain.UserID, id domain.RequestID, profile *domain.ProfileID) (RequestView, error) {
	chosen, err := s.profileFor(ctx, profile)
	if err != nil {
		return RequestView{}, err
	}
	return s.decide(ctx, id, domain.StatusPending, func(row *models.RequestRow) domain.Message {
		now := s.clock.Now().UTC()
		row.Status, row.ProfileID, row.DecidedBy, row.DecidedAt = domain.StatusApproved, chosen, &admin, &now
		return approved(*row, admin, false)
	})
}

func (s *RequestService) profileFor(ctx context.Context, profile *domain.ProfileID) (domain.ProfileID, error) {
	if profile == nil {
		return s.quality.DefaultProfile(ctx)
	}
	_, err := s.quality.Profile(ctx, *profile)
	if errors.Is(err, apperr.ErrNotFound) {
		return "", domain.ErrUnknownProfile.With("no quality profile %s", *profile)
	}
	return *profile, err
}

// Decline declines a pending request.
func (s *RequestService) Decline(ctx context.Context, admin domain.UserID, id domain.RequestID, reason string) (RequestView, error) {
	return s.decide(ctx, id, domain.StatusPending, func(row *models.RequestRow) domain.Message {
		now := s.clock.Now().UTC()
		row.Status, row.DecidedBy, row.DecidedAt = domain.StatusDeclined, &admin, &now
		if reason != "" {
			row.DeclineReason = &reason
		}
		return events.RequestDeclined{Request: row.ID, User: row.UserID, Reason: reason}
	})
}

// Retry approves a failed request again, so Catalog tries to add its Title once more.
func (s *RequestService) Retry(ctx context.Context, admin domain.UserID, id domain.RequestID) (RequestView, error) {
	return s.decide(ctx, id, domain.StatusFailed, func(row *models.RequestRow) domain.Message {
		now := s.clock.Now().UTC()
		row.Status, row.DecidedBy, row.DecidedAt, row.FailureReason = domain.StatusApproved, &admin, &now, nil
		return approved(*row, admin, false)
	})
}

// decide changes a request that must be in status from, saves it, and publishes the event of the change. The save
// comes first, because a handler can link the request to its Title at once.
func (s *RequestService) decide(ctx context.Context, id domain.RequestID, from domain.RequestStatus, change func(row *models.RequestRow) domain.Message) (RequestView, error) {
	err := s.db.Write(ctx, func(ctx context.Context) error {
		row, err := s.requests.RequestRow(ctx, id)
		if err != nil {
			return err
		}
		if row.Status != from {
			return domain.ErrWrongStatus.With("request is %s", row.Status)
		}
		decided := change(&row)
		if err := s.requests.Save(ctx, row); err != nil {
			return err
		}
		return s.publish(ctx, decided)
	})
	if err != nil {
		return RequestView{}, err
	}
	return s.view(ctx, id)
}

// Cancel deletes the user's own pending request.
func (s *RequestService) Cancel(ctx context.Context, user domain.UserID, id domain.RequestID) error {
	return s.db.Write(ctx, func(ctx context.Context) error {
		current, err := s.requests.RequestRow(ctx, id)
		if err != nil {
			return err
		}
		if current.UserID != user {
			return domain.ErrNotYours
		}
		if current.Status != domain.StatusPending {
			return domain.ErrWrongStatus.With("request is %s", current.Status)
		}
		if err := s.requests.Delete(ctx, id); err != nil {
			return err
		}
		return s.publish(ctx, events.RequestCancelled{Request: id, User: user})
	})
}

func approved(row models.RequestRow, by domain.UserID, auto bool) events.RequestApproved {
	return events.RequestApproved{
		Request:    row.ID,
		User:       row.UserID,
		Kind:       row.Kind,
		Tmdb:       row.TmdbID,
		Scope:      row.Scope,
		Seasons:    row.Seasons.V,
		Profile:    row.ProfileID,
		Auto:       auto,
		ApprovedBy: by,
	}
}

// Get returns one request the viewer may see. Others' requests are ErrNotFound without ViewOthersRequests.
func (s *RequestService) Get(ctx context.Context, viewer domain.Principal, id domain.RequestID) (RequestView, error) {
	view, err := s.view(ctx, id)
	if err != nil {
		return RequestView{}, err
	}
	if !seesEveryone(viewer) && view.User != viewer.User {
		return RequestView{}, domain.ErrRequestNotFound
	}
	return view, nil
}

// List returns the requests the viewer may see, newest first. Without ViewOthersRequests that is their own.
func (s *RequestService) List(ctx context.Context, viewer domain.Principal, q RequestQuery) (RequestList, error) {
	if !seesEveryone(viewer) {
		if q.User != nil && *q.User != viewer.User {
			return RequestList{}, domain.ErrHiddenUser
		}
		q.User = &viewer.User
	}
	visible := repositories.RequestFilter{User: q.User, Title: q.Title}
	counts, err := s.requests.CountByStatus(ctx, visible)
	if err != nil {
		return RequestList{}, err
	}
	result := RequestList{Items: []RequestView{}, Counts: counts}
	for _, status := range statusesOrAll(q.Statuses) {
		result.Total += counts[status]
	}
	if q.CountOnly {
		return result, nil
	}
	visible.Statuses = q.Statuses
	rows, err := s.requests.Requests(ctx, visible)
	if err != nil {
		return RequestList{}, err
	}
	result.Items, err = s.views(ctx, rows)
	return result, err
}

func statusesOrAll(statuses []domain.RequestStatus) []domain.RequestStatus {
	if len(statuses) == 0 {
		return domain.RequestStatus("").Values()
	}
	return slices.Compact(slices.Sorted(slices.Values(statuses)))
}

func seesEveryone(viewer domain.Principal) bool {
	return viewer.Admin || viewer.Permissions.ViewOthersRequests
}

func (s *RequestService) view(ctx context.Context, id domain.RequestID) (RequestView, error) {
	row, err := s.requests.RequestRow(ctx, id)
	if err != nil {
		return RequestView{}, err
	}
	views, err := s.views(ctx, []models.RequestRow{row})
	if err != nil {
		return RequestView{}, err
	}
	return views[0], nil
}

// views adds each requester's display name. A user Identity no longer knows shows without one.
func (s *RequestService) views(ctx context.Context, rows []models.RequestRow) ([]RequestView, error) {
	ids := make([]domain.UserID, 0, len(rows))
	for _, row := range rows {
		ids = append(ids, row.UserID)
	}
	names, err := s.names(ctx, ids)
	if err != nil {
		return nil, err
	}
	views := make([]RequestView, 0, len(rows))
	for _, row := range rows {
		views = append(views, RequestView{
			Request:       row.ToAPI(),
			RequesterName: names[row.UserID],
			DecidedBy:     row.DecidedBy,
			DecidedAt:     row.DecidedAt,
			DeclineReason: deref(row.DeclineReason),
			FailureReason: deref(row.FailureReason),
		})
	}
	return views, nil
}

// RequestedTitles are the titles whose events the user can see: the ones with their own request, or with any request.
func (s *RequestService) RequestedTitles(ctx context.Context, user domain.Principal) ([]domain.TitleID, error) {
	return s.requests.RequestedTitles(ctx, user.User, user.Permissions.ViewOthersRequests)
}

// LinkTitle links a request to the Title Catalog added or monitored for it, and builds its items.
// Unknown requests and requests no longer approved are ignored.
func (s *RequestService) LinkTitle(ctx context.Context, id domain.RequestID, title domain.TitleID) error {
	row, err := s.requests.RequestRow(ctx, id)
	if errors.Is(err, apperr.ErrNotFound) {
		return nil
	}
	if err != nil || !slices.Contains(trackingStatuses, row.Status) {
		return err
	}
	row.TitleID = &title
	if row.Status == domain.StatusApproved {
		row.Status = domain.StatusProcessing
	}
	if err := s.own(ctx, title, []domain.UserID{row.UserID}); err != nil {
		return err
	}
	if err := s.track(ctx, row); err != nil {
		return err
	}
	return s.publish(ctx, events.RequestLinked{Request: id, User: row.UserID, Title: title})
}

// ExtendItems adds newly wanted episodes to the approved requests on a Title.
func (s *RequestService) ExtendItems(ctx context.Context, title domain.TitleID) error {
	rows, err := s.requests.Requests(ctx, repositories.RequestFilter{Title: &title, Statuses: trackingStatuses})
	if err != nil {
		return err
	}
	for _, row := range rows {
		if err := s.track(ctx, row); err != nil {
			return err
		}
	}
	return nil
}

// track stores the request's items in scope and saves it. A new item makes an AVAILABLE request partial again.
// Items whose files are already in the library count as available at once.
func (s *RequestService) track(ctx context.Context, row models.RequestRow) error {
	items, err := s.itemsInScope(ctx, row)
	if err != nil {
		return err
	}
	added, err := s.requests.AddItems(ctx, items)
	if err != nil {
		return err
	}
	if added && row.Status == domain.StatusAvailable {
		row.Status = domain.StatusPartiallyAvailable
	}
	if err := s.requests.Save(ctx, row); err != nil {
		return err
	}
	return s.markInLibrary(ctx, row)
}

// markInLibrary marks the request's items whose files Library already has, then settles the request.
func (s *RequestService) markInLibrary(ctx context.Context, row models.RequestRow) error {
	var episodes []domain.EpisodeID
	if row.Kind == domain.MediaKindSeries {
		found, err := s.library.AvailableEpisodes(ctx, *row.TitleID)
		if err != nil || len(found) == 0 {
			return err
		}
		episodes = found
	} else if files, err := s.library.FilesForTitle(ctx, *row.TitleID); err != nil || len(files) == 0 {
		return err
	}
	return s.markItems(ctx, row.ID, episodes, s.clock.Now().UTC())
}

// markItems sets availableAt on the request's movie item when episodes is nil, else on those episodes'
// items, then settles the request.
func (s *RequestService) markItems(ctx context.Context, id domain.RequestID, episodes []domain.EpisodeID, now time.Time) error {
	if err := s.requests.MarkItemsAvailable(ctx, id, episodes, now); err != nil {
		return err
	}
	counted, err := s.requests.RequestRow(ctx, id)
	if err != nil {
		return err
	}
	return s.settle(ctx, counted, now)
}

// MarkAvailable records that a Title's movie or episodes are available, then moves each approved
// request on it: some items available is PARTIALLY_AVAILABLE, all of them AVAILABLE. A request publishes
// RequestAvailable the first time it becomes AVAILABLE, and never again.
func (s *RequestService) MarkAvailable(ctx context.Context, title domain.TitleID, episodes []domain.EpisodeID) error {
	rows, err := s.requests.Requests(ctx, repositories.RequestFilter{Title: &title, Statuses: trackingStatuses})
	if err != nil {
		return err
	}
	now := s.clock.Now().UTC()
	for _, row := range rows {
		var confirmed []domain.EpisodeID
		if row.Kind == domain.MediaKindSeries {
			confirmed = append([]domain.EpisodeID{}, episodes...)
		}
		if err := s.markItems(ctx, row.ID, confirmed, now); err != nil {
			return err
		}
	}
	return nil
}

// settle derives a linked request's status from its item progress.
func (s *RequestService) settle(ctx context.Context, row models.RequestRow, now time.Time) error {
	switch {
	case row.AvailableItems == 0:
		return nil
	case row.AvailableItems < row.TotalItems:
		row.Status = domain.StatusPartiallyAvailable
	default:
		row.Status = domain.StatusAvailable
	}
	first := row.Status == domain.StatusAvailable && row.AvailableAt == nil
	if first {
		row.AvailableAt = &now
	}
	if err := s.requests.Save(ctx, row); err != nil {
		return err
	}
	if !first {
		return nil
	}
	return s.publish(ctx, events.RequestAvailable{Request: row.ID, User: row.UserID, Title: *row.TitleID})
}

// itemsInScope is the movie, or every wanted (monitored and released) episode in the request's seasons.
func (s *RequestService) itemsInScope(ctx context.Context, row models.RequestRow) ([]models.ItemRow, error) {
	if row.Kind == domain.MediaKindMovie {
		return []models.ItemRow{{RequestID: row.ID}}, nil
	}
	scope := domain.WantedScope{Title: *row.TitleID}
	if row.Scope != domain.ScopeAllSeasons {
		if len(row.Seasons.V) == 0 {
			return []models.ItemRow{}, nil
		}
		scope.Seasons = row.Seasons.V
	}
	wanted, err := s.catalog.WantedEpisodeIDs(ctx, []domain.WantedScope{scope})
	if err != nil {
		return nil, err
	}
	episodes, known := wanted[*row.TitleID]
	if !known {
		return nil, nil
	}
	items := []models.ItemRow{}
	for _, id := range episodes {
		items = append(items, models.ItemRow{RequestID: row.ID, EpisodeID: &id})
	}
	return items, nil
}

// Fail marks an approved request FAILED when Catalog could not add its Title.
func (s *RequestService) Fail(ctx context.Context, id domain.RequestID, reason string) error {
	row, err := s.requests.RequestRow(ctx, id)
	if errors.Is(err, apperr.ErrNotFound) {
		return nil
	}
	if err != nil || row.Status != domain.StatusApproved {
		return err
	}
	row.Status, row.FailureReason = domain.StatusFailed, &reason
	return s.requests.Save(ctx, row)
}

func (s *RequestService) publish(ctx context.Context, m domain.Message) error {
	return s.events.Publish(ctx, m)
}

func deref(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}
