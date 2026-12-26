package providers

import (
	"cmp"
	"context"
	"slices"
	"strings"
	"sync"
	"time"

	"magpie/internal/domain"
	"magpie/internal/events"
	"magpie/internal/utils/decision"
)

func (st *ActiveSearch) StepNow() SearchStep {
	st.Mu.Lock()
	defer st.Mu.Unlock()
	return st.step()
}

// IndexerRun is one indexer's part in a search.
type IndexerRun struct {
	Indexer domain.Indexer
	Status  events.IndexerRunStatus
	// Message says why it FAILED or was SKIPPED.
	Message string
}

// SearchSnapshot is a search's cached state, for a dialog that reconnects or refreshes.
type SearchSnapshot struct {
	ID        domain.SearchID
	Title     domain.TitleID
	Trigger   domain.SearchTrigger
	StartedAt time.Time
	Completed bool
	Cancelled bool
	Profile   domain.Profile
	Indexers  []IndexerRun
	// Releases are in arrival order, ranked as of now.
	Releases []domain.ReleaseDecision
}

type ReleaseKey struct {
	indexer int
	guid    string
}

// settlePhase is where a search that grabs on its own stands with that grab.
type settlePhase string

const (
	// settleNever: an interactive search, where the user grabs.
	settleNever   settlePhase = ""
	SettleWaiting settlePhase = "WAITING"
	// settleQueued: the automatic grab is queued and the search completes once it ran.
	settleQueued settlePhase = "QUEUED"
	settleDone   settlePhase = "DONE"
)

// heldReasons are the rejections that send a release to the pending queue.
var heldReasons = []domain.RejectionReason{domain.RejectDelayed, domain.RejectPending}

// SearchStep is what a change to a search asks of the service: queue its automatic grab, publish its completion.
type SearchStep struct {
	Settle    bool
	Completed bool
	Done      events.SearchCompleted
}

// ActiveSearch is one search and its cached results. Every change emits under mu, so the events of one
// search reach the live gateway in the order they were decided.
type ActiveSearch struct {
	ID        domain.SearchID
	Trigger   domain.SearchTrigger
	StartedAt time.Time
	Input     *decision.DecisionInput
	// Quiet searches (RSS and the pending queue) publish no search events; only their grabs show.
	Quiet bool
	// CacheFor is how long an indexer's answer to one query is reused.
	CacheFor time.Duration
	Ctx      context.Context
	Cancel   context.CancelFunc
	Emit     func(events.SearchResultsReceived)

	Mu        sync.Mutex
	Expiry    *time.Timer
	Window    *time.Timer
	Runs      []IndexerRun
	releases  []decision.DecidedRelease
	Keys      map[ReleaseKey]bool
	completed bool
	cancelled bool
	Settle    settlePhase
	// windowClosed is set once the settle window passed.
	windowClosed bool
	// held is set when the automatic grab left releases in the pending queue.
	held bool
	// Tried holds releases already grabbed or rejected, so the fallback never picks them again.
	Tried map[domain.ReleaseID]bool
	// TriedHashes catches the same torrent listed by another indexer.
	TriedHashes map[string]bool
	grabbed     *domain.DownloadID
}

// step reports what the search's latest change asks for. Caller holds mu.
func (st *ActiveSearch) step() SearchStep {
	s := SearchStep{Settle: st.claimSettle()}
	s.Done, s.Completed = st.completion()
	return s
}

// claimSettle moves a waiting search to its automatic grab once every indexer answered, a release nothing
// can beat arrived, or the settle window passed with something accepted. Caller holds mu.
func (st *ActiveSearch) claimSettle() bool {
	if st.Settle != SettleWaiting || st.cancelled {
		return false
	}
	early := slices.ContainsFunc(st.releases, func(d decision.DecidedRelease) bool { return d.Accepted() && st.Input.GrabsEarly(d.Candidate) })
	windowPassed := st.windowClosed && slices.ContainsFunc(st.releases, decision.DecidedRelease.Accepted)
	if !st.allReported() && !early && !windowPassed {
		return false
	}
	st.Settle = settleQueued
	return true
}

func (st *ActiveSearch) allReported() bool {
	return !slices.ContainsFunc(st.Runs, func(r IndexerRun) bool { return r.Status == events.IndexerPending })
}

func (st *ActiveSearch) CloseWindow() SearchStep {
	st.Mu.Lock()
	defer st.Mu.Unlock()
	st.windowClosed = true
	return st.step()
}

// grabPending says if the automatic grab still has to run. Caller holds mu.
func (st *ActiveSearch) grabPending() bool {
	return st.Settle == settleQueued || (st.Settle == SettleWaiting && !st.cancelled)
}

// FinishSettle records that the automatic grab ran; held says it left releases pending.
func (st *ActiveSearch) FinishSettle(held bool) SearchStep {
	st.Mu.Lock()
	defer st.Mu.Unlock()
	if st.Settle == settleQueued {
		st.Settle = settleDone
		st.held = held
	}
	return st.step()
}

func (st *ActiveSearch) IsCancelled() bool {
	st.Mu.Lock()
	defer st.Mu.Unlock()
	return st.cancelled
}

func (st *ActiveSearch) StopTimers() {
	st.Mu.Lock()
	defer st.Mu.Unlock()
	st.Expiry.Stop()
	if st.Window != nil {
		st.Window.Stop()
	}
}

// HeldReleases are the releases waiting only on the delay or the pending queue, among those keep allows.
func (st *ActiveSearch) HeldReleases(keep func(decision.DecidedRelease) bool) []decision.DecidedRelease {
	st.Mu.Lock()
	defer st.Mu.Unlock()
	return slices.DeleteFunc(slices.Clone(st.releases), func(d decision.DecidedRelease) bool {
		onlyHeld := !d.Accepted() && !slices.ContainsFunc(d.Rejections, func(r domain.Rejection) bool {
			return !r.Temporary || !slices.Contains(heldReasons, r.Reason)
		})
		return !onlyHeld || !keep(d)
	})
}

// Try claims a release for a grab. It is false when the release was tried before.
func (st *ActiveSearch) Try(id domain.ReleaseID) bool {
	st.Mu.Lock()
	defer st.Mu.Unlock()
	if st.Tried[id] {
		return false
	}
	st.Tried[id] = true
	return true
}

// Untry gives a release back after a grab that failed before reaching qBittorrent.
func (st *ActiveSearch) Untry(id domain.ReleaseID) {
	st.Mu.Lock()
	defer st.Mu.Unlock()
	delete(st.Tried, id)
}

func (st *ActiveSearch) NoteHash(hash string) {
	st.Mu.Lock()
	defer st.Mu.Unlock()
	st.TriedHashes[strings.ToLower(hash)] = true
}

// NextUntried claims the best accepted release not tried yet among those keep allows, in the automatic
// order. A grabbing search skips a release whose agreed seeders are below MinAutomaticSeeders.
func (st *ActiveSearch) NextUntried(keep func(decision.DecidedRelease) bool) (decision.DecidedRelease, bool) {
	st.Mu.Lock()
	defer st.Mu.Unlock()
	order := decision.AutomaticRanking(st.releases)
	accepted := slices.DeleteFunc(slices.Clone(st.releases), func(d decision.DecidedRelease) bool {
		return !d.Accepted() || st.Tried[d.ID] || !keep(d) ||
			(d.Candidate.Item.InfoHash != "" && st.TriedHashes[strings.ToLower(d.Candidate.Item.InfoHash)]) ||
			(decision.GrabbingSearches.Has(st.Trigger) && order.Seeders(d) < decision.MinAutomaticSeeders)
	})
	if len(accepted) == 0 {
		return decision.DecidedRelease{}, false
	}
	slices.SortFunc(accepted, order.Compare)
	st.Tried[accepted[0].ID] = true
	return accepted[0], true
}

// ranking is the order the search shows: the automatic one for a search that grabs on its own. Caller holds mu.
func (st *ActiveSearch) ranking() decision.Ranking {
	if st.Trigger == domain.TriggerInteractive {
		return decision.InteractiveRanking
	}
	return decision.AutomaticRanking(st.releases)
}

// AcceptedAny reports whether any release passed the decision engine.
func (st *ActiveSearch) AcceptedAny() bool {
	st.Mu.Lock()
	defer st.Mu.Unlock()
	return slices.ContainsFunc(st.releases, decision.DecidedRelease.Accepted)
}

// GrabbedAs records a grab, so a search that completes afterwards reports GRABBED.
func (st *ActiveSearch) GrabbedAs(id domain.DownloadID) {
	st.Mu.Lock()
	defer st.Mu.Unlock()
	if st.grabbed == nil {
		st.grabbed = &id
	}
}

func (st *ActiveSearch) runIndex(prowlarrID int) int {
	return slices.IndexFunc(st.Runs, func(r IndexerRun) bool { return r.Indexer.ProwlarrID == prowlarrID })
}

// Fail reports an indexer FAILED unless it already answered.
func (st *ActiveSearch) Fail(ix domain.Indexer, message string) SearchStep {
	st.Mu.Lock()
	defer st.Mu.Unlock()
	i := st.runIndex(ix.ProwlarrID)
	if i < 0 || st.Runs[i].Status != events.IndexerPending {
		return SearchStep{}
	}
	st.Runs[i].Status, st.Runs[i].Message = events.IndexerFailed, message
	st.Emit(events.SearchResultsReceived{Search: st.ID, Title: st.Input.Title.ID, Indexer: ix.Name, Status: events.IndexerFailed, Message: message, Releases: []domain.ReleaseDecision{}})
	return st.step()
}

// Answer adds an indexer's decided releases. A late answer replaces the FAILED its timeout reported,
// as long as the search is still open.
func (st *ActiveSearch) Answer(ix domain.Indexer, status events.IndexerRunStatus, message string, decided []decision.DecidedRelease) SearchStep {
	st.Mu.Lock()
	defer st.Mu.Unlock()
	i := st.runIndex(ix.ProwlarrID)
	if i < 0 || st.cancelled || st.Runs[i].Status == events.IndexerDone || st.Runs[i].Status == events.IndexerSkipped {
		return SearchStep{}
	}
	st.Runs[i].Status, st.Runs[i].Message = status, message
	added := st.Add(ix, decided)

	current := decision.Ranks(st.releases, st.ranking())
	decisions := make([]domain.ReleaseDecision, 0, len(added))
	for _, d := range st.releases[len(st.releases)-len(added):] {
		decisions = append(decisions, d.Decision(current[d.ID]))
	}
	st.Emit(events.SearchResultsReceived{Search: st.ID, Title: st.Input.Title.ID, Indexer: ix.Name, Status: status, Message: message, Releases: decisions})
	return st.step()
}

// Add keeps the releases the search hasn't seen from that indexer yet. Caller holds mu.
func (st *ActiveSearch) Add(ix domain.Indexer, decided []decision.DecidedRelease) []domain.ReleaseID {
	added := make([]domain.ReleaseID, 0, len(decided))
	for _, d := range decided {
		key := ReleaseKey{indexer: ix.ProwlarrID, guid: domain.ReleaseGUID(d.Candidate.Item)}
		if st.Keys[key] {
			continue
		}
		st.Keys[key] = true
		d.ID = domain.NewID[domain.ReleaseID]()
		d.Arrival = len(st.releases)
		st.releases = append(st.releases, d)
		added = append(added, d.ID)
	}
	return added
}

// CancelPending marks every indexer still running FAILED with message, so the search completes.
func (st *ActiveSearch) CancelPending(message string) SearchStep {
	st.Mu.Lock()
	defer st.Mu.Unlock()
	if st.cancelled {
		return SearchStep{}
	}
	st.cancelled = true
	for i, run := range st.Runs {
		if run.Status != events.IndexerPending {
			continue
		}
		st.Runs[i].Status, st.Runs[i].Message = events.IndexerFailed, message
		st.Emit(events.SearchResultsReceived{Search: st.ID, Title: st.Input.Title.ID, Indexer: run.Indexer.Name, Status: events.IndexerFailed, Message: message, Releases: []domain.ReleaseDecision{}})
	}
	return st.step()
}

// completion returns SearchCompleted the first time every indexer has reported and any automatic grab
// has run. Caller holds mu.
func (st *ActiveSearch) completion() (events.SearchCompleted, bool) {
	if st.completed || st.grabPending() || !st.allReported() {
		return events.SearchCompleted{}, false
	}
	st.completed = true
	done := events.SearchCompleted{
		Search:         st.ID,
		Title:          st.Input.Title.ID,
		Total:          len(st.releases),
		FailedIndexers: []string{},
	}
	for _, d := range st.releases {
		if d.Accepted() {
			done.Accepted++
		}
	}
	switch {
	case st.grabbed != nil:
		done.Outcome, done.Grabbed = events.OutcomeGrabbed, st.grabbed
	case st.held:
		done.Outcome = events.OutcomePendingDelay
	case st.Settle == settleNever && done.Accepted > 0:
		done.Outcome = events.OutcomeReleasesFound
	case done.Total == 0:
		done.Outcome = events.OutcomeNoReleases
	default:
		done.Outcome = events.OutcomeNothingAccepted
	}
	for _, run := range st.Runs {
		if run.Status == events.IndexerFailed {
			done.FailedIndexers = append(done.FailedIndexers, run.Indexer.Name)
		}
	}
	return done, true
}

func (st *ActiveSearch) Release(id domain.ReleaseID) (decision.DecidedRelease, bool) {
	st.Mu.Lock()
	defer st.Mu.Unlock()
	i := slices.IndexFunc(st.releases, func(d decision.DecidedRelease) bool { return d.ID == id })
	if i < 0 {
		return decision.DecidedRelease{}, false
	}
	return st.releases[i], true
}

func (st *ActiveSearch) Snapshot() SearchSnapshot {
	st.Mu.Lock()
	defer st.Mu.Unlock()
	current := decision.Ranks(st.releases, st.ranking())
	decisions := make([]domain.ReleaseDecision, 0, len(st.releases))
	for _, d := range st.releases {
		decisions = append(decisions, d.Decision(current[d.ID]))
	}
	runs := slices.Clone(st.Runs)
	slices.SortFunc(runs, func(a, b IndexerRun) int { return cmp.Compare(a.Indexer.Name, b.Indexer.Name) })
	return SearchSnapshot{
		ID:        st.ID,
		Title:     st.Input.Title.ID,
		Trigger:   st.Trigger,
		StartedAt: st.StartedAt,
		Completed: st.completed,
		Cancelled: st.cancelled,
		Profile:   st.Input.Profile.Profile(),
		Indexers:  runs,
		Releases:  decisions,
	}
}
