package services

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"sync"
	"time"

	"magpie/internal/clients"
	"magpie/internal/database"
	"magpie/internal/domain"
	"magpie/internal/events"
	"magpie/internal/providers"
	"magpie/internal/repositories"
	"magpie/internal/utils"
	"magpie/internal/utils/decision"
	"magpie/internal/utils/parse"

	"github.com/bwees/gusset"
	"github.com/bwees/gusset/apperr"
)

// Messages shown for an indexer that FAILED or was SKIPPED.
const (
	messageSkipped   = "No ID search, and the title search found nothing"
	messageCancelled = "Search cancelled"
	messageTimeout   = "No answer in %s"
)

// grabsOnItsOwn are the triggers whose searches grab without the user.
var grabsOnItsOwn = decision.TriggerSet{domain.TriggerRSS, domain.TriggerAuto, domain.TriggerUserAuto, domain.TriggerRegrab}

type SearchService struct {
	*Base
	prowlarr    clients.Prowlarr
	qbittorrent clients.QBittorrent
	searches    *providers.SearchRegistry
	queue       *providers.SearchQueue

	life    context.Context
	stop    context.CancelFunc
	running sync.WaitGroup

	mu      sync.Mutex
	results map[string]cachedResult
}

type cachedResult struct {
	items   []domain.TorznabItem
	expires time.Time
}

// indexerAnswer is what an indexer's query tiers came back with.
type indexerAnswer struct {
	items   []domain.TorznabItem
	status  events.IndexerRunStatus
	message string
	err     error
	// asked is false when every tier was answered from the cache.
	asked bool
}

func NewSearchService(
	base *Base, prowlarr clients.Prowlarr, qbittorrent clients.QBittorrent, searches *providers.SearchRegistry, queue *providers.SearchQueue,
) *SearchService {
	life, stop := context.WithCancel(context.Background())
	return &SearchService{
		Base: base, prowlarr: prowlarr, qbittorrent: qbittorrent, searches: searches, queue: queue,
		life: life, stop: stop, results: map[string]cachedResult{},
	}
}

// OnStop cancels every search and waits for its indexer queries to return.
func (s *SearchService) OnStop(context.Context) error {
	s.stop()
	for _, st := range s.searches.All() {
		st.StopTimers()
	}
	s.running.Wait()
	return nil
}

func (s *SearchService) newSearch(req domain.SearchRequest, in *decision.DecisionInput, options IndexerOptions) *providers.ActiveSearch {
	st := &providers.ActiveSearch{
		ID:          domain.NewID[domain.SearchID](),
		Trigger:     req.Trigger,
		StartedAt:   s.clock.Now().UTC(),
		Input:       in,
		CacheFor:    options.ResultCache.Std(),
		Keys:        map[providers.ReleaseKey]bool{},
		Tried:       map[domain.ReleaseID]bool{},
		TriedHashes: map[string]bool{},
	}
	if grabsOnItsOwn.Has(req.Trigger) {
		st.Settle = providers.SettleWaiting
	}
	st.Ctx, st.Cancel = context.WithCancel(s.life)
	st.Emit = func(e events.SearchResultsReceived) { emit(context.WithoutCancel(s.life), s.events, e) }
	return st
}

// keep caches a search's results until they expire.
func (s *SearchService) keep(st *providers.ActiveSearch, options IndexerOptions) {
	st.Mu.Lock()
	st.Expiry = time.AfterFunc(searchRetention(options), func() { s.expire(st) })
	st.Mu.Unlock()
	s.searches.Add(st)
}

// Start records the search, publishes SearchStarted and asks every indexer whose caps cover the title's
// kind in parallel. Results stream out as SearchResultsReceived. A search that grabs on its own does so
// once every indexer answered, the settle window passed or a release nothing can beat arrived.
func (s *SearchService) Start(ctx context.Context, req domain.SearchRequest) (providers.SearchSnapshot, error) {
	in, target, err := s.decisionInput(ctx, req)
	if err != nil {
		return providers.SearchSnapshot{}, err
	}
	options, err := IndexerOptionsKey.Get(ctx, s.settings)
	if err != nil {
		return providers.SearchSnapshot{}, err
	}
	window, err := repositories.SettleWindowKey.Get(ctx, s.settings)
	if err != nil {
		return providers.SearchSnapshot{}, err
	}
	indexers, err := s.acquisition.Indexers(ctx, false)
	if err != nil {
		return providers.SearchSnapshot{}, err
	}

	st := s.newSearch(req, in, options)
	names := []string{}
	for _, ix := range indexers {
		if ix.Caps.Covers(target.Title.Kind) {
			st.Runs = append(st.Runs, providers.IndexerRun{Indexer: ix, Status: events.IndexerPending})
			names = append(names, ix.Name)
		}
	}

	started := events.SearchStarted{
		Search:      st.ID,
		Title:       target.Title.ID,
		Episodes:    utils.NonNil(req.Episodes),
		Trigger:     req.Trigger,
		Interactive: req.Trigger == domain.TriggerInteractive,
		Indexers:    names,
	}
	err = s.db.Write(ctx, func(ctx context.Context) error {
		if err := repositories.InsertSearch(s.db.Conn(ctx), started, st.StartedAt); err != nil {
			return err
		}
		return s.events.Publish(ctx, started)
	})
	if err != nil {
		st.Cancel()
		return providers.SearchSnapshot{}, err
	}

	s.keep(st, options)
	if st.Settle == providers.SettleWaiting {
		st.Mu.Lock()
		st.Window = time.AfterFunc(window.Std(), func() { s.follow(st, st.CloseWindow()) })
		st.Mu.Unlock()
	}

	timeout := options.SearchTimeout.Std()
	targets := seasonTargets(target, in.Episodes)
	for _, run := range st.Runs {
		plans, hasIDTier := queryPlans(run.Indexer.Caps, targets)
		s.running.Add(1)
		go s.ask(st, run.Indexer, plans, hasIDTier, timeout)
	}
	s.follow(st, st.StepNow())
	return st.Snapshot(), nil
}

// searchRetention is how long a search's results stay cached. Turning the per-query cache off doesn't
// drop a search while its dialog may still be open.
func searchRetention(o IndexerOptions) time.Duration {
	return cmp.Or(o.ResultCache.Std(), DefaultResultCache)
}

// follow does what a change to a search asked for.
func (s *SearchService) follow(st *providers.ActiveSearch, step providers.SearchStep) {
	if step.Settle {
		if err := s.jobs.Enqueue(context.WithoutCancel(s.life), SettleSearch{Search: st.ID}); err != nil {
			slog.Error("queueing the automatic grab; the search completes without one", "search", st.ID, "error", err)
			s.follow(st, st.FinishSettle(false))
		}
	}
	if step.Completed {
		s.publishCompleted(st, step.Done)
	}
}

func (s *SearchService) decisionInput(ctx context.Context, req domain.SearchRequest) (*decision.DecisionInput, searchTarget, error) {
	title, err := s.catalog.Title(ctx, req.Title)
	if err != nil {
		return nil, searchTarget{}, titleGone(err)
	}
	target := searchTarget{Title: title}
	in := &decision.DecisionInput{Trigger: req.Trigger, Now: s.clock.Now(), Title: title, Removed: req.Removed}

	if title.Kind == domain.MediaKindSeries {
		if in.Episodes, err = s.catalog.Episodes(ctx, title.ID); err != nil {
			return nil, searchTarget{}, titleGone(err)
		}
	}
	if target.Episodes, err = pickEpisodes(in.Episodes, req.Episodes); err != nil {
		return nil, searchTarget{}, err
	}
	in.Searched = target.Episodes
	if in.Languages, err = s.wantedLanguages(ctx, title.ID); err != nil {
		return nil, searchTarget{}, err
	}

	if in.Profile, err = s.quality.TitleProfile(ctx, title); err != nil {
		return nil, searchTarget{}, err
	}
	upgrades, err := titleUpgradesEnabled(ctx, s.settings, title)
	if err != nil {
		return nil, searchTarget{}, err
	}
	in.UpgradesDisabled = !upgrades
	files, err := s.library.FilesForTitle(ctx, title.ID)
	if err != nil {
		return nil, searchTarget{}, err
	}
	in.Files = scoreFiles(files, title, in.Profile)
	if in.Blocklist, err = s.acquisition.Blocklist(ctx, title.ID); err != nil {
		return nil, searchTarget{}, err
	}
	downloads, err := s.acquisition.TitleDownloads(ctx, title.ID)
	if err != nil {
		return nil, searchTarget{}, err
	}
	in.Queue, in.History = in.GrabsOf(downloads)
	held, err := s.acquisition.PendingReleases(ctx, title.ID)
	if err != nil {
		return nil, searchTarget{}, err
	}
	in.Pending = decision.PendingGrabs(held, title, in.Profile)
	in.MaxScore = in.Profile.MaxAttainableScore()
	delay, err := repositories.DefaultDelayKey.Get(ctx, s.settings)
	if err != nil {
		return nil, searchTarget{}, err
	}
	in.Delay = delay.Std()
	if in.MaximumSize, err = MaximumSizeKey.Get(ctx, s.settings); err != nil {
		return nil, searchTarget{}, err
	}
	in.FreeSpace = sync.OnceValues(s.freeSpace)
	return in, target, nil
}

// titleGone is ErrTitleNotFound for a title that Catalog no longer has, also when it left while the search started.
func titleGone(err error) error {
	if errors.Is(err, apperr.ErrNotFound) {
		return domain.ErrTitleNotFound
	}
	return err
}

func (s *SearchService) wantedLanguages(ctx context.Context, title domain.TitleID) ([]domain.Language, error) {
	wanted, err := s.catalog.WantedLanguages(ctx, title)
	if err != nil {
		return nil, titleGone(err)
	}
	languages := make([]domain.Language, 0, len(wanted))
	for _, w := range wanted {
		languages = append(languages, w.Language)
	}
	return languages, nil
}

// pickEpisodes resolves the requested episode IDs; a movie takes none.
func pickEpisodes(all []domain.Episode, ids []domain.EpisodeID) ([]domain.Episode, error) {
	picked := make([]domain.Episode, 0, len(ids))
	for _, id := range ids {
		i := slices.IndexFunc(all, func(ep domain.Episode) bool { return ep.ID == id })
		if i < 0 {
			return nil, domain.ErrInvalidSearch.With("episode %s isn't part of the title", id)
		}
		picked = append(picked, all[i])
	}
	return picked, nil
}

// scoreFiles evaluates the title's library files by their original release name, else their path.
func scoreFiles(files []domain.MediaFile, title domain.Title, p decision.ScoringProfile) []decision.ExistingFile {
	scored := make([]decision.ExistingFile, 0, len(files))
	for _, f := range files {
		scored = append(scored, scoreFile(f, title, p))
	}
	return scored
}

func scoreFile(f domain.MediaFile, title domain.Title, p decision.ScoringProfile) decision.ExistingFile {
	release := fileRelease(f, title.Kind)
	facts := decision.ReleaseFacts{Release: release, SizeBytes: f.Size, OriginalLanguage: title.OriginalLanguage}
	return decision.ExistingFile{File: f, Eval: decision.Evaluate(facts, p), Group: release.Group}
}

func fileRelease(f domain.MediaFile, kind domain.MediaKind) parse.Release {
	var release parse.Release
	var err error
	if f.ReleaseName != "" {
		release, err = parse.ParseRelease(f.ReleaseName, kind)
	} else {
		release, err = parse.ParseFile(f.Path, kind)
	}
	if err != nil {
		release = parse.Release{Name: cmp.Or(f.ReleaseName, f.Path), Kind: kind}
	}
	if f.Quality.ID != int(parse.QualityUnknown) {
		release.Quality = f.Quality
	}
	return release
}

func (s *SearchService) freeSpace() (int64, bool) {
	free, err := s.qbittorrent.FreeSpace(s.life)
	if err != nil {
		slog.Warn("download disk free space unknown; skipping the free-space check", "error", err)
		return 0, false
	}
	return free, true
}

// ask runs one indexer's query plans, one per searched season. After the timeout it reports FAILED but keeps
// waiting, so a late answer still streams into the open search.
func (s *SearchService) ask(st *providers.ActiveSearch, ix domain.Indexer, plans [][]clients.TorznabQuery, hasIDTier bool, timeout time.Duration) {
	defer s.running.Done()
	result := make(chan indexerAnswer, 1)
	s.running.Add(1)
	go func() {
		defer s.running.Done()
		result <- s.query(st, ix, plans, hasIDTier)
	}()

	timer := time.NewTimer(timeout)
	defer timer.Stop()
	select {
	case answer := <-result:
		s.answered(st, ix, answer)
		return
	case <-timer.C:
		s.recordHealth(ix, fmt.Sprintf(messageTimeout, timeout))
		s.follow(st, st.Fail(ix, fmt.Sprintf(messageTimeout, timeout)))
	}
	if answer := <-result; answer.err == nil {
		s.answered(st, ix, answer)
	}
}

func (s *SearchService) answered(st *providers.ActiveSearch, ix domain.Indexer, answer indexerAnswer) {
	if answer.err != nil {
		if st.Ctx.Err() != nil {
			return
		}
		message := indexerErrorMessage(answer.err)
		s.recordHealth(ix, message)
		s.follow(st, st.Fail(ix, message))
		return
	}
	if answer.asked {
		s.recordHealth(ix, "")
	}
	s.follow(st, st.Answer(ix, answer.status, answer.message, st.Input.DecideAll(answer.items, ix)))
}

// query runs each plan, trying its tiers in turn until one returns releases.
func (s *SearchService) query(st *providers.ActiveSearch, ix domain.Indexer, plans [][]clients.TorznabQuery, hasIDTier bool) indexerAnswer {
	answer := indexerAnswer{status: events.IndexerDone}
	for _, plan := range plans {
		for _, q := range plan {
			items, asked, err := s.cachedSearch(st, ix, q)
			answer.asked = answer.asked || asked
			if err != nil {
				answer.err = err
				return answer
			}
			if len(items) > 0 {
				answer.items = append(answer.items, items...)
				break
			}
		}
	}
	if len(answer.items) == 0 && !hasIDTier {
		answer.status, answer.message = events.IndexerSkipped, messageSkipped
	}
	return answer
}

func (s *SearchService) cachedSearch(st *providers.ActiveSearch, ix domain.Indexer, q clients.TorznabQuery) (items []domain.TorznabItem, asked bool, err error) {
	key := fmt.Sprintf("%d|%s", ix.ProwlarrID, q.CacheKey())
	now := s.clock.Now()
	s.mu.Lock()
	cached, hit := s.results[key]
	s.mu.Unlock()
	if hit && now.Before(cached.expires) {
		return cached.items, false, nil
	}
	items, err = s.prowlarr.Search(st.Ctx, ix.ProwlarrID, q)
	if err != nil || st.CacheFor == 0 {
		return items, true, err
	}
	s.mu.Lock()
	s.results[key] = cachedResult{items: items, expires: now.Add(st.CacheFor)}
	s.mu.Unlock()
	return items, true, nil
}

func indexerErrorMessage(err error) string {
	var failed *clients.ErrIndexerFailed
	switch {
	case errors.As(err, &failed):
		return failed.Message
	case errors.Is(err, clients.ErrTimeout):
		return "Prowlarr didn't answer in time"
	case errors.Is(err, clients.ErrUnauthorized):
		return "Prowlarr rejected the API key"
	case errors.Is(err, clients.ErrDownloadServiceUnavailable):
		return "Prowlarr is unreachable"
	}
	return err.Error()
}

// recordHealth writes an indexer's answer to its health; failure is "" for a good answer. Writes outlive
// Close's cancel, which waits for them.
func (s *SearchService) recordHealth(ix domain.Indexer, failure string) {
	err := s.acquisition.RecordIndexerAnswer(context.WithoutCancel(s.life), ix.ProwlarrID, failure, s.clock.Now().UTC())
	if err != nil {
		slog.Error("recording indexer health", "indexer", ix.Name, "error", err)
	}
}

func (s *SearchService) publishCompleted(st *providers.ActiveSearch, done events.SearchCompleted) {
	if err := recordCompletion(context.WithoutCancel(s.life), s.db, s.events, st, done, s.clock.Now().UTC()); err != nil {
		slog.Error("publishing SearchCompleted", "search", done.Search, "error", err)
	}
}

// recordCompletion stores a search's counts and publishes SearchCompleted, unless the search is quiet.
func recordCompletion(ctx context.Context, d *database.DB, events *gusset.Events, st *providers.ActiveSearch, done events.SearchCompleted, at time.Time) error {
	return d.Write(ctx, func(ctx context.Context) error {
		if err := repositories.CompleteSearch(d.Conn(ctx), done, at); err != nil || st.Quiet {
			return err
		}
		return events.Publish(ctx, done)
	})
}

// Search returns a search's cached state. ErrSearchNotFound once it expired.
func (s *SearchService) Search(id domain.SearchID) (providers.SearchSnapshot, error) {
	st, err := s.searches.Find(id)
	if err != nil {
		return providers.SearchSnapshot{}, err
	}
	return st.Snapshot(), nil
}

// Cancel stops a search's in-flight queries; indexers that hadn't answered report FAILED. Its results stay cached.
func (s *SearchService) Cancel(id domain.SearchID) error {
	st, err := s.searches.Find(id)
	if err != nil {
		return err
	}
	s.cancel(st)
	return nil
}

func (s *SearchService) cancel(st *providers.ActiveSearch) {
	st.Cancel()
	s.follow(st, st.CancelPending(messageCancelled))
}

// expire drops a search from the cache. An automatic grab that never ran no longer holds up its completion.
func (s *SearchService) expire(st *providers.ActiveSearch) {
	st.StopTimers()
	s.cancel(st)
	s.follow(st, st.FinishSettle(false))
	s.searches.Remove(st.ID)
	s.mu.Lock()
	defer s.mu.Unlock()
	for key, cached := range s.results {
		if !s.clock.Now().Before(cached.expires) {
			delete(s.results, key)
		}
	}
}
