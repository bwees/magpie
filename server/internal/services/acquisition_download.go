package services

import (
	"cmp"
	"context"
	"errors"
	"log/slog"
	"slices"
	"sync"
	"time"

	"magpie/internal/clients"
	"magpie/internal/domain"
	"magpie/internal/events"
	"magpie/internal/providers"
	"magpie/internal/repositories"
	"magpie/internal/utils"
	"magpie/internal/utils/decision"

	"github.com/bwees/gusset/apperr"
)

var (
	ErrReleaseUnavailable     = apperr.New(apperr.KindUnavailable, "release_unavailable", "The release couldn't be fetched from its indexer")
	ErrQBittorrentUnavailable = apperr.New(apperr.KindUnavailable, "qbittorrent_unavailable", "qBittorrent is unreachable")
)

func releaseUnavailable(err error) error {
	return ErrReleaseUnavailable.With("The release couldn't be fetched from its indexer: %s", utils.RootCause(err))
}

// qbittorrentError is what a person sees when the port failed.
func qbittorrentError(err error) error {
	switch {
	case errors.Is(err, clients.ErrUnauthorized):
		return ErrQBittorrentUnavailable.With("qBittorrent rejected the API key")
	case errors.Is(err, clients.ErrDownloadServiceUnavailable), errors.Is(err, clients.ErrTimeout):
		return ErrQBittorrentUnavailable.With("qBittorrent is unreachable: %s", utils.RootCause(err))
	}
	return err
}

type GrabResult struct {
	Status      domain.GrabStatus
	Download    *domain.DownloadID // set unless rejected
	BlockedFile *string            // set when rejected
	Next        *domain.DownloadID // the fallback grab after a rejection
}

type DownloadService struct {
	*Base
	prowlarr    clients.Prowlarr
	qbittorrent clients.QBittorrent
	location    clients.DownloadLocation
	files       clients.DownloadFiles
	searches    *providers.SearchRegistry
	queue       *providers.SearchQueue

	syncMu sync.Mutex
	rid    int64

	mu sync.Mutex
	// live is the last progress seen per download, for change detection and the downloads list.
	live  map[domain.DownloadID]events.DownloadProgressed
	marks map[domain.DownloadID]domain.ProgressMark
	// savedMarks are the marks as last stored, so a restart resumes the stall and metadata clocks.
	savedMarks map[domain.DownloadID]domain.ProgressMark
	// grabbing holds one lock per title, so two searches settling at once can't both grab its items.
	grabbing map[domain.TitleID]*sync.Mutex
}

func NewDownloadService(
	base *Base, prowlarr clients.Prowlarr, qbittorrent clients.QBittorrent, location clients.DownloadLocation, files clients.DownloadFiles,
	searches *providers.SearchRegistry, queue *providers.SearchQueue,
) *DownloadService {
	return &DownloadService{
		Base: base, prowlarr: prowlarr, qbittorrent: qbittorrent, location: location, files: files, searches: searches, queue: queue,
		live:       map[domain.DownloadID]events.DownloadProgressed{},
		marks:      map[domain.DownloadID]domain.ProgressMark{},
		savedMarks: map[domain.DownloadID]domain.ProgressMark{},
		grabbing:   map[domain.TitleID]*sync.Mutex{},
	}
}

// lockTitle holds the title's grab lock until the returned func is called.
func (s *DownloadService) lockTitle(title domain.TitleID) func() {
	s.mu.Lock()
	lock, ok := s.grabbing[title]
	if !ok {
		lock = &sync.Mutex{}
		s.grabbing[title] = lock
	}
	s.mu.Unlock()
	lock.Lock()
	return lock.Unlock
}

// rejection is a release dropped by the blocked-file check, a timeout or a failure.
type rejection struct {
	Title       domain.TitleID
	Episodes    []domain.EpisodeID
	Release     string
	InfoHash    string
	Indexer     string
	Reason      domain.RejectionReason
	BlockedFile *string
	Temporary   bool
	// Download is set when the release was in qBittorrent.
	Download *domain.TrackedDownload
	// Failure is set for a failed download, which also publishes DownloadFailed.
	Failure string
	// State is where the dropped download ends; FAILED when unset.
	State domain.DownloadState
}

// grabOutcome is everything one grab, check or fallback decided, committed in one transaction.
type grabOutcome struct {
	search     *providers.ActiveSearch
	added      *domain.TrackedDownload
	rejections []rejection
}

func (o grabOutcome) next() *domain.DownloadID {
	if o.added == nil {
		return nil
	}
	id := o.added.ID
	return &id
}

type grabSettings struct {
	options DownloadOptions
	blocked blockedFiles
	seeding domain.SeedingMode
}

func (s *DownloadService) grabSettings(ctx context.Context) (grabSettings, error) {
	options, err := DownloadOptionsKey.Get(ctx, s.settings)
	if err != nil {
		return grabSettings{}, err
	}
	blocked, err := options.blockedFiles()
	if err != nil {
		return grabSettings{}, err
	}
	seeding, err := SeedingModeKey.Get(ctx, s.settings)
	return grabSettings{options: options, blocked: blocked, seeding: seeding}, err
}

// CheckClient asks qBittorrent for its WebAPI version. Below 2.15 it returns ErrUnsupportedVersion.
func (s *DownloadService) CheckClient(ctx context.Context) error {
	_, err := s.qbittorrent.Version(ctx)
	return qbittorrentError(err)
}

// Grab sends a release from a search's cached results to qBittorrent. A rejected release needs
// override, which skips the decision engine but not the blocked-file check.
func (s *DownloadService) Grab(ctx context.Context, searchID domain.SearchID, releaseID domain.ReleaseID, override bool) (GrabResult, error) {
	st, err := s.searches.Find(searchID)
	if err != nil {
		return GrabResult{}, err
	}
	release, ok := st.Release(releaseID)
	if !ok {
		return GrabResult{}, domain.ErrReleaseNotFound
	}
	if !release.Accepted() && !override {
		return GrabResult{}, domain.ErrReleaseRejected
	}
	if err := s.CheckClient(ctx); err != nil {
		return GrabResult{}, err
	}
	cfg, err := s.grabSettings(ctx)
	if err != nil {
		return GrabResult{}, err
	}
	defer s.lockTitle(st.Input.Title.ID)()
	if !st.Try(releaseID) {
		return GrabResult{}, domain.ErrAlreadyGrabbed
	}
	added, rejected, err := s.attempt(ctx, st, release, override, cfg)
	if err != nil {
		st.Untry(releaseID)
		return GrabResult{}, err
	}
	out := grabOutcome{search: st, added: added}
	if rejected != nil {
		out.rejections = []rejection{*rejected}
		s.fallback(ctx, &out, cfg)
	}
	if err := s.commit(ctx, out); err != nil {
		return GrabResult{}, err
	}
	switch {
	case rejected != nil:
		return GrabResult{Status: domain.GrabRejected, BlockedFile: rejected.BlockedFile, Next: out.next()}, nil
	case added.State == domain.DownloadStateAwaitingMetadata:
		return GrabResult{Status: domain.GrabChecking, Download: out.next()}, nil
	}
	return GrabResult{Status: domain.GrabDownloading, Download: out.next()}, nil
}

// fallback grabs the next accepted, not yet tried release of the search, skipping those that are rejected
// in turn. Without a cached search it leaves the outcome as is, and commit queues a fresh search.
func (s *DownloadService) fallback(ctx context.Context, out *grabOutcome, cfg grabSettings) {
	s.fallbackWhere(ctx, out, cfg, anyRelease)
}

func anyRelease(decision.DecidedRelease) bool { return true }

// fallbackWhere is fallback among the releases keep allows. Each release is checked against the blocklist
// and the queue as they are now, so it isn't grabbed when another search grabbed its items since. The
// caller holds the title's grab lock.
func (s *DownloadService) fallbackWhere(ctx context.Context, out *grabOutcome, cfg grabSettings, keep func(decision.DecidedRelease) bool) {
	if out.search == nil {
		return
	}
	for {
		next, ok := out.search.NextUntried(keep)
		if !ok {
			return
		}
		rejections, err := s.recheck(ctx, out, next)
		if err != nil {
			slog.WarnContext(ctx, "rereading the queue before a grab failed; grabbing nothing", "title", out.search.Input.Title.ID, "error", err)
			return
		}
		if len(rejections) > 0 {
			slog.InfoContext(ctx, "skipping a release grabbed, blocklisted or no longer an allowed upgrade since the search started",
				"release", next.Candidate.Item.Title, "reason", rejections[0].Reason)
			continue
		}
		added, rejected, err := s.attempt(ctx, out.search, next, false, cfg)
		switch {
		case err != nil:
			slog.WarnContext(ctx, "fallback grab failed; trying the next release", "release", next.Candidate.Item.Title, "error", err)
		case rejected != nil:
			out.rejections = append(out.rejections, *rejected)
		default:
			out.added = added
			return
		}
	}
}

// recheck runs grabTimeSpecs on the title's upgrade switch, blocklist and downloads as they are now. The
// downloads this outcome drops don't count as queued.
func (s *DownloadService) recheck(ctx context.Context, out *grabOutcome, d decision.DecidedRelease) ([]domain.Rejection, error) {
	in := *out.search.Input
	in.Now = s.clock.Now()
	in.Removed = slices.Concat(in.Removed, out.dropped())
	title, err := s.catalog.Title(ctx, in.Title.ID)
	if err != nil {
		return nil, err
	}
	upgrades, err := titleUpgradesEnabled(ctx, s.settings, title)
	if err != nil {
		return nil, err
	}
	in.UpgradesDisabled = !upgrades
	if in.Blocklist, err = s.acquisition.Blocklist(ctx, in.Title.ID); err != nil {
		return nil, err
	}
	downloads, err := s.acquisition.TitleDownloads(ctx, in.Title.ID)
	if err != nil {
		return nil, err
	}
	in.Queue, in.History = in.GrabsOf(downloads)
	return decision.RunTier(decision.GrabTimeSpecs, d.Candidate, &in), nil
}

func (o grabOutcome) dropped() []domain.DownloadID {
	ids := []domain.DownloadID{}
	for _, r := range o.rejections {
		if r.Download != nil {
			ids = append(ids, r.Download.ID)
		}
	}
	return ids
}

// torrentSource is a release's .torrent, or the magnet to add instead.
type torrentSource struct {
	torrent []byte
	magnet  string
}

func (s *DownloadService) fetch(ctx context.Context, item domain.TorznabItem) (torrentSource, error) {
	if item.DownloadURL != "" {
		payload, err := s.prowlarr.Download(ctx, item.DownloadURL)
		switch {
		case err == nil && payload.MagnetRedirect != "":
			return torrentSource{magnet: payload.MagnetRedirect}, nil
		case err == nil:
			return torrentSource{torrent: payload.Torrent}, nil
		case item.MagnetURI == "":
			return torrentSource{}, releaseUnavailable(err)
		}
	}
	if item.MagnetURI == "" {
		return torrentSource{}, releaseUnavailable(errors.New("it has no download link"))
	}
	return torrentSource{magnet: item.MagnetURI}, nil
}

// attempt adds one release to qBittorrent. A .torrent is checked here and never added when it holds a
// Blocked file; a magnet is added to stop once its metadata arrives, and the poll checks it then.
func (s *DownloadService) attempt(ctx context.Context, st *providers.ActiveSearch, d decision.DecidedRelease, override bool, cfg grabSettings) (*domain.TrackedDownload, *rejection, error) {
	source, err := s.fetch(ctx, d.Candidate.Item)
	if err != nil {
		return nil, nil, err
	}
	if source.torrent == nil {
		hash, err := s.qbittorrent.AddTorrent(ctx, clients.TorrentRequest{Magnet: source.magnet, StopCondition: clients.StopMetadataReceived})
		if err != nil {
			return nil, nil, qbittorrentError(err)
		}
		st.NoteHash(hash)
		return s.newDownload(st, d, override, hash, hash, domain.DownloadStateAwaitingMetadata, cfg), nil, nil
	}

	meta, err := ParseTorrent(source.torrent)
	if err != nil {
		return nil, nil, releaseUnavailable(err)
	}
	st.NoteHash(meta.InfoHash)
	if file, blocked := cfg.blocked.firstMatch(meta.Files); blocked {
		r := releaseRejection(st, d, meta.InfoHash)
		r.Reason, r.BlockedFile = domain.RejectBlockedFile, &file
		return nil, &r, nil
	}
	hash, err := s.qbittorrent.AddTorrent(ctx, clients.TorrentRequest{Torrent: source.torrent, StopCondition: clients.StopNone})
	if err != nil {
		return nil, nil, qbittorrentError(err)
	}
	return s.newDownload(st, d, override, hash, meta.InfoHash, domain.DownloadStateDownloading, cfg), nil, nil
}

func releaseRejection(st *providers.ActiveSearch, d decision.DecidedRelease, infoHash string) rejection {
	return rejection{
		Title:    st.Input.Title.ID,
		Episodes: acquisitionEpisodeIDs(d.Candidate),
		Release:  d.Candidate.Item.Title,
		InfoHash: infoHash,
		Indexer:  d.Candidate.Indexer.Name,
	}
}

func acquisitionEpisodeIDs(c decision.ReleaseCandidate) []domain.EpisodeID {
	ids := make([]domain.EpisodeID, 0, len(c.Episodes))
	for _, ep := range c.Episodes {
		ids = append(ids, ep.ID)
	}
	return ids
}

func (s *DownloadService) newDownload(st *providers.ActiveSearch, d decision.DecidedRelease, override bool, qbitHash, infoHash string, state domain.DownloadState, cfg grabSettings) *domain.TrackedDownload {
	c := d.Candidate
	seeding := cfg.seeding
	if c.Indexer.Settings.SeedingOverride != domain.OverrideUseGlobal {
		seeding = domain.SeedingMode(c.Indexer.Settings.SeedingOverride)
	}
	searchID := st.ID
	return &domain.TrackedDownload{
		Download: domain.Download{
			ID:          domain.NewID[domain.DownloadID](),
			Title:       st.Input.Title.ID,
			Episodes:    acquisitionEpisodeIDs(c),
			Search:      &searchID,
			ReleaseName: c.Item.Title,
			Indexer:     c.Indexer.Name,
			InfoHash:    infoHash,
			Quality:     c.Eval.Quality,
			CFScore:     c.Eval.Score,
			State:       state,
			SeedingMode: seeding,
			GrabbedAt:   s.clock.Now().UTC(),
		},
		IndexerID: c.Indexer.ProwlarrID,
		QbitHash:  qbitHash,
		Release:   d.ID,
		SizeBytes: c.Item.SizeBytes,
		Trigger:   st.Trigger,
		Override:  override,
	}
}

// droppable are the states a rejection can drop a download from.
var droppable = []domain.DownloadState{domain.DownloadStateAwaitingMetadata, domain.DownloadStateDownloading, domain.DownloadStateCompleted, domain.DownloadStateImportPendingUser}

// commit stores a grab outcome and publishes its events. When nothing was grabbed after a rejection,
// it queues a fresh AUTO search for the rejected release's items.
func (s *DownloadService) commit(ctx context.Context, out grabOutcome) error {
	now := s.clock.Now().UTC()
	next := out.next()
	err := s.db.Write(context.WithoutCancel(ctx), func(ctx context.Context) error {
		stored := make([]rejection, 0, len(out.rejections))
		for _, r := range out.rejections {
			changed, err := s.storeRejection(ctx, r, now)
			if err != nil {
				return err
			}
			if changed {
				stored = append(stored, r)
			}
		}
		if out.added != nil {
			if err := repositories.InsertDownload(s.db.Conn(ctx), *out.added); err != nil {
				return err
			}
			if err := s.events.Publish(ctx, grabbedEvent(*out.added)); err != nil {
				return err
			}
		} else if len(out.rejections) > 0 {
			first := out.rejections[0]
			if err := s.queue.Add(ctx, domain.SearchRequest{Title: first.Title, Episodes: utils.NonNil(first.Episodes), Trigger: domain.TriggerAuto}, 0); err != nil {
				return err
			}
		}
		for _, r := range stored {
			if err := s.publishRejection(ctx, r, next); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return err
	}
	if out.added != nil && out.search != nil {
		out.search.GrabbedAs(out.added.ID)
	}
	for _, r := range out.rejections {
		if r.Download != nil {
			s.forget(r.Download.ID)
		}
	}
	return nil
}

// storeRejection reports false for a download that something else dropped first.
func (s *DownloadService) storeRejection(ctx context.Context, r rejection, now time.Time) (bool, error) {
	if r.Download != nil {
		moved, err := repositories.MoveDownload(s.db.Conn(ctx), r.Download.ID, droppable, map[string]any{
			"state": cmp.Or(r.State, domain.DownloadStateFailed), "removed_at": now, "failure": cmp.Or(r.Failure, string(r.Reason)),
		})
		if err != nil || !moved {
			return false, err
		}
	}
	entry := domain.BlocklistEntry{Title: r.Title, InfoHash: r.InfoHash, ReleaseName: r.Release, Indexer: r.Indexer, Reason: domain.BlocklistReason(r.Reason), At: now}
	if r.Temporary {
		expires := now.Add(domain.TemporaryBlockFor)
		entry.ExpiresAt = &expires
	}
	_, err := repositories.InsertBlocklistEntry(s.db.Conn(ctx), entry)
	return err == nil, err
}

func (s *DownloadService) publishRejection(ctx context.Context, r rejection, next *domain.DownloadID) error {
	rejected := events.ReleaseRejected{
		Title: r.Title, Release: r.Release, InfoHash: r.InfoHash, Indexer: r.Indexer,
		Reason: r.Reason, BlockedFile: r.BlockedFile, Next: next,
	}
	if r.Download != nil {
		rejected.Download = &r.Download.ID
	}
	if r.Download != nil && r.Failure != "" {
		failed := events.DownloadFailed{Download: r.Download.ID, Title: r.Title, Reason: r.Failure}
		if err := s.events.Publish(ctx, failed); err != nil {
			return err
		}
	}
	return s.events.Publish(ctx, rejected)
}

func grabbedEvent(d domain.TrackedDownload) events.ReleaseGrabbed {
	return events.ReleaseGrabbed{
		Download: d.ID, Title: d.Title, Episodes: utils.NonNil(d.Episodes), Release: d.ReleaseName, Indexer: d.Indexer,
		InfoHash: d.InfoHash, Quality: d.Quality, CFScore: d.CFScore, Trigger: d.Trigger, Override: d.Override,
	}
}
