package acquisition

import (
	"cmp"
	"context"
	"errors"
	"log/slog"
	"slices"
	"sync"
	"time"

	"magpie/internal/acquisition/api"
	catalogapi "magpie/internal/catalog/api"
	"magpie/internal/domain"
	"magpie/internal/platform/db"
	"magpie/internal/platform/settings"

	"github.com/bwees/gusset"
	"github.com/bwees/gusset/apperr"
)

var (
	ErrReleaseUnavailable     = apperr.New(apperr.KindUnavailable, "release_unavailable", "The release couldn't be fetched from its indexer")
	ErrQBittorrentUnavailable = apperr.New(apperr.KindUnavailable, "qbittorrent_unavailable", "qBittorrent is unreachable")
)

func releaseUnavailable(err error) error {
	return ErrReleaseUnavailable.With("The release couldn't be fetched from its indexer: %s", rootCause(err))
}

// qbittorrentError is what a person sees when the port failed.
func qbittorrentError(err error) error {
	switch {
	case errors.Is(err, ErrUnauthorized):
		return ErrQBittorrentUnavailable.With("qBittorrent rejected the API key")
	case errors.Is(err, ErrUnavailable), errors.Is(err, ErrTimeout):
		return ErrQBittorrentUnavailable.With("qBittorrent is unreachable: %s", rootCause(err))
	}
	return err
}

// GrabStatus is where a grab stands when the grab request answers.
type GrabStatus string

const (
	// GrabChecking: a magnet waits for its file list before any content downloads.
	GrabChecking    GrabStatus = "CHECKING"
	GrabDownloading GrabStatus = "DOWNLOADING"
	// GrabRejected: the release held a Blocked file; Next is the release grabbed instead, if any.
	GrabRejected GrabStatus = "REJECTED"
)

func (GrabStatus) Values() []GrabStatus {
	return []GrabStatus{GrabChecking, GrabDownloading, GrabRejected}
}

type GrabResult struct {
	Status      GrabStatus
	Download    *domain.DownloadID // set unless rejected
	BlockedFile *string            // set when rejected
	Next        *domain.DownloadID // the fallback grab after a rejection
}

// DownloadService grabs releases into qBittorrent, checks their files, follows their progress and
// falls back to the next cached release when one is rejected.
type DownloadService struct {
	db          *db.DB
	repo        *Repository
	catalog     catalogapi.Reader
	prowlarr    Prowlarr
	qbittorrent QBittorrent
	location    DownloadLocation
	files       DownloadFiles
	store       *settings.Store
	events      *gusset.Events
	jobs        *gusset.Jobs
	clock       *gusset.Clock
	searches    *SearchRegistry
	queue       *SearchQueue

	syncMu sync.Mutex
	rid    int64

	mu sync.Mutex
	// live is the last progress seen per download, for change detection and the downloads list.
	live  map[domain.DownloadID]api.DownloadProgressed
	marks map[domain.DownloadID]progressMark
	// savedMarks are the marks as last stored, so a restart resumes the stall and metadata clocks.
	savedMarks map[domain.DownloadID]progressMark
	// grabbing holds one lock per title, so two searches settling at once can't both grab its items.
	grabbing map[domain.TitleID]*sync.Mutex
}

func NewDownloadService(
	d *db.DB, repo *Repository, catalog catalogapi.Reader, prowlarr Prowlarr, qbittorrent QBittorrent, location DownloadLocation,
	files DownloadFiles, store *settings.Store, events *gusset.Events, jobs *gusset.Jobs, clock *gusset.Clock,
	searches *SearchRegistry, queue *SearchQueue,
) *DownloadService {
	return &DownloadService{
		db: d, repo: repo, catalog: catalog, prowlarr: prowlarr, qbittorrent: qbittorrent, location: location, files: files,
		store: store, events: events, jobs: jobs, clock: clock, searches: searches, queue: queue,
		live:       map[domain.DownloadID]api.DownloadProgressed{},
		marks:      map[domain.DownloadID]progressMark{},
		savedMarks: map[domain.DownloadID]progressMark{},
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
	Reason      api.RejectionReason
	BlockedFile *string
	Temporary   bool
	// Download is set when the release was in qBittorrent.
	Download *download
	// Failure is set for a failed download, which also publishes DownloadFailed.
	Failure string
	// State is where the dropped download ends; FAILED when unset.
	State api.DownloadState
}

// grabOutcome is everything one grab, check or fallback decided, committed in one transaction.
type grabOutcome struct {
	search     *search
	added      *download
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
	seeding api.SeedingMode
}

func (s *DownloadService) settings(ctx context.Context) (grabSettings, error) {
	options, err := DownloadOptionsKey.Get(ctx, s.store)
	if err != nil {
		return grabSettings{}, err
	}
	blocked, err := options.blockedFiles()
	if err != nil {
		return grabSettings{}, err
	}
	seeding, err := SeedingModeKey.Get(ctx, s.store)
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
	st, err := s.searches.find(searchID)
	if err != nil {
		return GrabResult{}, err
	}
	release, ok := st.release(releaseID)
	if !ok {
		return GrabResult{}, ErrReleaseNotFound
	}
	if !release.accepted() && !override {
		return GrabResult{}, ErrReleaseRejected
	}
	if err := s.CheckClient(ctx); err != nil {
		return GrabResult{}, err
	}
	cfg, err := s.settings(ctx)
	if err != nil {
		return GrabResult{}, err
	}
	defer s.lockTitle(st.input.Title.ID)()
	if !st.try(releaseID) {
		return GrabResult{}, ErrAlreadyGrabbed
	}
	added, rejected, err := s.attempt(ctx, st, release, override, cfg)
	if err != nil {
		st.untry(releaseID)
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
		return GrabResult{Status: GrabRejected, BlockedFile: rejected.BlockedFile, Next: out.next()}, nil
	case added.State == api.StateAwaitingMetadata:
		return GrabResult{Status: GrabChecking, Download: out.next()}, nil
	}
	return GrabResult{Status: GrabDownloading, Download: out.next()}, nil
}

// fallback grabs the next accepted, not yet tried release of the search, skipping those that are rejected
// in turn. Without a cached search it leaves the outcome as is, and commit queues a fresh search.
func (s *DownloadService) fallback(ctx context.Context, out *grabOutcome, cfg grabSettings) {
	s.fallbackWhere(ctx, out, cfg, anyRelease)
}

func anyRelease(decidedRelease) bool { return true }

// fallbackWhere is fallback among the releases keep allows. Each release is checked against the blocklist
// and the queue as they are now, so it isn't grabbed when another search grabbed its items since. The
// caller holds the title's grab lock.
func (s *DownloadService) fallbackWhere(ctx context.Context, out *grabOutcome, cfg grabSettings, keep func(decidedRelease) bool) {
	if out.search == nil {
		return
	}
	for {
		next, ok := out.search.nextUntried(keep)
		if !ok {
			return
		}
		rejections, err := s.recheck(ctx, out, next)
		if err != nil {
			slog.WarnContext(ctx, "rereading the queue before a grab failed; grabbing nothing", "title", out.search.input.Title.ID, "error", err)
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
func (s *DownloadService) recheck(ctx context.Context, out *grabOutcome, d decidedRelease) ([]api.Rejection, error) {
	in := *out.search.input
	in.Now = s.clock.Now()
	in.Removed = slices.Concat(in.Removed, out.dropped())
	title, err := s.catalog.Title(ctx, in.Title.ID)
	if err != nil {
		return nil, err
	}
	upgrades, err := titleUpgradesEnabled(ctx, s.store, title)
	if err != nil {
		return nil, err
	}
	in.UpgradesDisabled = !upgrades
	if in.Blocklist, err = s.repo.Blocklist(ctx, in.Title.ID); err != nil {
		return nil, err
	}
	downloads, err := s.repo.titleDownloads(ctx, in.Title.ID)
	if err != nil {
		return nil, err
	}
	in.Queue, in.History = in.grabsOf(downloads)
	return runTier(grabTimeSpecs, d.Candidate, &in), nil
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

func (s *DownloadService) fetch(ctx context.Context, item TorznabItem) (torrentSource, error) {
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
func (s *DownloadService) attempt(ctx context.Context, st *search, d decidedRelease, override bool, cfg grabSettings) (*download, *rejection, error) {
	source, err := s.fetch(ctx, d.Candidate.Item)
	if err != nil {
		return nil, nil, err
	}
	if source.torrent == nil {
		hash, err := s.qbittorrent.AddTorrent(ctx, AddRequest{Magnet: source.magnet, StopCondition: StopMetadataReceived})
		if err != nil {
			return nil, nil, qbittorrentError(err)
		}
		st.noteHash(hash)
		return s.newDownload(st, d, override, hash, hash, api.StateAwaitingMetadata, cfg), nil, nil
	}

	meta, err := ParseTorrent(source.torrent)
	if err != nil {
		return nil, nil, releaseUnavailable(err)
	}
	st.noteHash(meta.InfoHash)
	if file, blocked := cfg.blocked.firstMatch(meta.Files); blocked {
		r := releaseRejection(st, d, meta.InfoHash)
		r.Reason, r.BlockedFile = api.RejectBlockedFile, &file
		return nil, &r, nil
	}
	hash, err := s.qbittorrent.AddTorrent(ctx, AddRequest{Torrent: source.torrent, StopCondition: StopNone})
	if err != nil {
		return nil, nil, qbittorrentError(err)
	}
	return s.newDownload(st, d, override, hash, meta.InfoHash, api.StateDownloading, cfg), nil, nil
}

func releaseRejection(st *search, d decidedRelease, infoHash string) rejection {
	return rejection{
		Title:    st.input.Title.ID,
		Episodes: episodeIDs(d.Candidate),
		Release:  d.Candidate.Item.Title,
		InfoHash: infoHash,
		Indexer:  d.Candidate.Indexer.Name,
	}
}

func episodeIDs(c candidate) []domain.EpisodeID {
	ids := make([]domain.EpisodeID, 0, len(c.Episodes))
	for _, ep := range c.Episodes {
		ids = append(ids, ep.ID)
	}
	return ids
}

func (s *DownloadService) newDownload(st *search, d decidedRelease, override bool, qbitHash, infoHash string, state api.DownloadState, cfg grabSettings) *download {
	c := d.Candidate
	seeding := cfg.seeding
	if c.Indexer.Settings.SeedingOverride != OverrideUseGlobal {
		seeding = api.SeedingMode(c.Indexer.Settings.SeedingOverride)
	}
	searchID := st.id
	return &download{
		Download: api.Download{
			ID:          domain.NewID[domain.DownloadID](),
			Title:       st.input.Title.ID,
			Episodes:    episodeIDs(c),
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
		Trigger:   st.trigger,
		Override:  override,
	}
}

// droppable are the states a rejection can drop a download from.
var droppable = []api.DownloadState{api.StateAwaitingMetadata, api.StateDownloading, api.StateCompleted, api.StateImportPendingUser}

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
			if err := insertDownload(s.db.Conn(ctx), *out.added); err != nil {
				return err
			}
			if err := s.events.Publish(ctx, grabbedEvent(*out.added)); err != nil {
				return err
			}
		} else if len(out.rejections) > 0 {
			first := out.rejections[0]
			if err := s.queue.add(ctx, SearchRequest{Title: first.Title, Episodes: nonNil(first.Episodes), Trigger: api.TriggerAuto}, 0); err != nil {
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
		out.search.grabbedAs(out.added.ID)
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
		moved, err := moveDownload(s.db.Conn(ctx), r.Download.ID, droppable, map[string]any{
			"state": cmp.Or(r.State, api.StateFailed), "removed_at": now, "failure": cmp.Or(r.Failure, string(r.Reason)),
		})
		if err != nil || !moved {
			return false, err
		}
	}
	entry := api.BlocklistEntry{Title: r.Title, InfoHash: r.InfoHash, ReleaseName: r.Release, Indexer: r.Indexer, Reason: api.BlocklistReason(r.Reason), At: now}
	if r.Temporary {
		expires := now.Add(TemporaryBlockFor)
		entry.ExpiresAt = &expires
	}
	_, err := insertBlocklistEntry(s.db.Conn(ctx), entry)
	return err == nil, err
}

func (s *DownloadService) publishRejection(ctx context.Context, r rejection, next *domain.DownloadID) error {
	rejected := api.ReleaseRejected{
		Title: r.Title, Release: r.Release, InfoHash: r.InfoHash, Indexer: r.Indexer,
		Reason: r.Reason, BlockedFile: r.BlockedFile, Next: next,
	}
	if r.Download != nil {
		rejected.Download = &r.Download.ID
	}
	if r.Download != nil && r.Failure != "" {
		failed := api.DownloadFailed{Download: r.Download.ID, Title: r.Title, Reason: r.Failure}
		if err := s.events.Publish(ctx, failed); err != nil {
			return err
		}
	}
	return s.events.Publish(ctx, rejected)
}

func grabbedEvent(d download) api.ReleaseGrabbed {
	return api.ReleaseGrabbed{
		Download: d.ID, Title: d.Title, Episodes: nonNil(d.Episodes), Release: d.ReleaseName, Indexer: d.Indexer,
		InfoHash: d.InfoHash, Quality: d.Quality, CFScore: d.CFScore, Trigger: d.Trigger, Override: d.Override,
	}
}
