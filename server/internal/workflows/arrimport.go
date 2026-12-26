package workflows

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"magpie/internal/arrimport"
	"magpie/internal/database"
	"magpie/internal/domain"
	"magpie/internal/events"
	"magpie/internal/repositories"
	"magpie/internal/services"

	"github.com/bwees/gusset"
	"github.com/bwees/gusset/apperr"
)

// Records per Importer call; each call is one transaction in its context.
const (
	titleBatch   = 20
	fileBatch    = 25
	historyBatch = 500
)

const (
	sonarrSuffix = " (TV)"
	radarrSuffix = " (Movies)"
)

// Importers are the contexts' migration entrypoints.
type Importers struct {
	Catalog     TitleImporter
	Acquisition QualityImporter
	Library     FileImporter
	Activity    TimelineImporter
}

// committer calls each Importer in step order. Every call is idempotent on source keys, so a resumed
// commit runs every step again: finished ones change nothing and return the IDs later steps need.
type committer struct {
	importers Importers
	plan      *arrimport.Plan
	options   arrimport.Options
	progress  func(step arrimport.CommitStep, done, total int)

	formats  map[domain.SourceKey]domain.CustomFormatID
	profiles map[domain.SourceKey]domain.ProfileID
	titles   map[domain.SourceKey]domain.TitleID
	episodes map[domain.SourceKey]domain.EpisodeID
	summary  arrimport.Summary
}

func newCommitter(importers Importers, plan *arrimport.Plan, options arrimport.Options, progress func(arrimport.CommitStep, int, int)) *committer {
	return &committer{
		importers: importers, plan: plan, options: options, progress: progress,
		formats: map[domain.SourceKey]domain.CustomFormatID{}, profiles: map[domain.SourceKey]domain.ProfileID{},
		titles: map[domain.SourceKey]domain.TitleID{}, episodes: map[domain.SourceKey]domain.EpisodeID{},
		summary: arrimport.Summary{Imported: map[arrimport.CommitStep]int{}, SkippedTitles: []string{}, MissingFiles: []string{}, UnmappedFiles: []string{}},
	}
}

func (c *committer) run(ctx context.Context) (arrimport.Summary, error) {
	runs := map[arrimport.CommitStep]func(context.Context) error{
		arrimport.StepFormats: c.commitFormats, arrimport.StepProfiles: c.commitProfiles, arrimport.StepDelays: c.commitDelays, arrimport.StepTitles: c.commitTitles,
		arrimport.StepRoots: c.commitRoots, arrimport.StepFiles: c.commitFiles, arrimport.StepBlocklist: c.commitBlocklist, arrimport.StepHistory: c.commitHistory,
	}
	for _, step := range arrimport.CommitSteps {
		if err := ctx.Err(); err != nil {
			return arrimport.Summary{}, err
		}
		if err := runs[step](ctx); err != nil {
			return arrimport.Summary{}, &StepError{Step: step, Err: err}
		}
	}
	return c.summary, nil
}

// StepError says which step a commit stopped at.
type StepError struct {
	Step arrimport.CommitStep
	Err  error
}

func (e *StepError) Error() string { return fmt.Sprintf("%s: %v", e.Step, e.Err) }

func (e *StepError) Unwrap() error { return e.Err }

func (c *committer) report(step arrimport.CommitStep, done, total int) {
	if c.progress != nil {
		c.progress(step, done, total)
	}
}

// batches runs fn over items in slices of size n, reporting progress after each.
func batches[T any](ctx context.Context, c *committer, step arrimport.CommitStep, items []T, n int, fn func([]T) error) error {
	c.report(step, 0, len(items))
	for start := 0; start < len(items); start += n {
		if err := ctx.Err(); err != nil {
			return err
		}
		end := min(start+n, len(items))
		if err := fn(items[start:end]); err != nil {
			return err
		}
		c.report(step, end, len(items))
	}
	return nil
}

func clashChoice(plan *arrimport.Plan, kind arrimport.ClashKind, name string) arrimport.ClashChoice {
	id := string(kind) + arrimport.KeySeparator + strings.ToLower(strings.TrimSpace(name))
	i := slices.IndexFunc(plan.Reviews.Clashes, func(c arrimport.Clash) bool { return c.ID == id })
	if i < 0 {
		return ""
	}
	return plan.Reviews.Clashes[i].Choice
}

func suffixed(name string, app arrimport.App) string {
	if app == arrimport.AppSonarr {
		return name + sonarrSuffix
	}
	return name + radarrSuffix
}

// chosenApp is the app whose version a clash choice keeps, and whether the choice keeps one version.
func chosenApp(choice arrimport.ClashChoice) (arrimport.App, bool) {
	switch choice {
	case arrimport.ClashSonarr:
		return arrimport.AppSonarr, true
	case arrimport.ClashRadarr:
		return arrimport.AppRadarr, true
	}
	return "", false
}

// finalSpecs are a format's translated specs plus its reviewed ones.
func finalSpecs(plan *arrimport.Plan, f arrimport.PlannedFormat) []domain.FormatSpec {
	specs := slices.Clone(f.Specs)
	for _, pending := range f.Pending {
		i := slices.IndexFunc(plan.Reviews.Specs, func(r arrimport.SpecReview) bool { return r.ID == pending.Review })
		if i < 0 || plan.Reviews.Specs[i].Decision != arrimport.SpecEdited {
			continue
		}
		spec := pending.Spec
		spec.Value = plan.Reviews.Specs[i].Value
		specs = append(specs, spec)
	}
	return specs
}

func (c *committer) commitFormats(ctx context.Context) error {
	in := make([]domain.ImportCustomFormat, 0, len(c.plan.Formats))
	for _, f := range c.plan.Formats {
		name, specs := f.Name, finalSpecs(c.plan, f)
		choice := clashChoice(c.plan, arrimport.ClashFormat, f.Name)
		if app, keepsOne := chosenApp(choice); keepsOne && app != f.App {
			kept := slices.IndexFunc(c.plan.Formats, func(o arrimport.PlannedFormat) bool { return o.App == app && strings.EqualFold(o.Name, f.Name) })
			specs = finalSpecs(c.plan, c.plan.Formats[kept])
		}
		if choice == arrimport.ClashKeepBoth {
			name = suffixed(name, f.App)
		}
		in = append(in, domain.ImportCustomFormat{Source: f.Source, Name: name, IncludeWhenRenaming: f.IncludeWhenRenaming, Specs: specs})
	}
	c.report(arrimport.StepFormats, 0, len(in))
	ids, err := c.importers.Acquisition.ImportCustomFormats(ctx, in)
	if err != nil {
		return err
	}
	c.formats = ids
	c.summary.Imported[arrimport.StepFormats] = len(in)
	c.report(arrimport.StepFormats, len(in), len(in))
	return nil
}

func (c *committer) commitProfiles(ctx context.Context) error {
	in := make([]domain.ImportQualityProfile, 0, len(c.plan.Profiles))
	for _, p := range c.plan.Profiles {
		chosen := p
		choice := clashChoice(c.plan, arrimport.ClashProfile, p.Name)
		if app, keepsOne := chosenApp(choice); keepsOne && app != p.App {
			kept := slices.IndexFunc(c.plan.Profiles, func(o arrimport.PlannedProfile) bool { return o.App == app && strings.EqualFold(o.Name, p.Name) })
			chosen = c.plan.Profiles[kept]
		}
		name := p.Name
		if choice == arrimport.ClashKeepBoth {
			name = suffixed(name, p.App)
		}
		scores := map[domain.CustomFormatID]int{}
		for source, score := range chosen.Scores {
			if id, ok := c.formats[source]; ok {
				scores[id] = score
			}
		}
		in = append(in, domain.ImportQualityProfile{
			Source: p.Source, Name: name, UpgradeAllowed: chosen.UpgradeAllowed, Items: chosen.Items, Cutoff: chosen.Cutoff,
			MinFormatScore: chosen.MinFormatScore, CutoffFormatScore: chosen.CutoffFormatScore,
			MinUpgradeFormatScore: chosen.MinUpgradeFormatScore, FormatScores: scores,
		})
	}
	c.report(arrimport.StepProfiles, 0, len(in))
	ids, err := c.importers.Acquisition.ImportQualityProfiles(ctx, in)
	if err != nil {
		return err
	}
	c.profiles = ids
	c.summary.Imported[arrimport.StepProfiles] = len(in)
	c.report(arrimport.StepProfiles, len(in), len(in))
	return nil
}

func (c *committer) commitDelays(ctx context.Context) error {
	c.report(arrimport.StepDelays, 0, len(c.plan.Delays))
	if err := c.importers.Acquisition.ImportDelayProfiles(ctx, c.plan.Delays); err != nil {
		return err
	}
	c.summary.Imported[arrimport.StepDelays] = len(c.plan.Delays)
	c.report(arrimport.StepDelays, len(c.plan.Delays), len(c.plan.Delays))
	return nil
}

// importable reports whether a title is committed: matched, and not a daily or anime series the user skipped.
func (c *committer) importable(t arrimport.PlannedTitle) bool {
	if t.Status != arrimport.TitleMatched {
		return false
	}
	review := cmpSource(t.SplitFrom, t.Source)
	i := slices.IndexFunc(c.plan.Reviews.SeriesTypes, func(r arrimport.SeriesTypeReview) bool { return r.ID == string(review) })
	return i < 0 || c.plan.Reviews.SeriesTypes[i].Decision != arrimport.SeriesTypeSkip
}

func cmpSource(a, b domain.SourceKey) domain.SourceKey {
	if a != "" {
		return a
	}
	return b
}

func (c *committer) commitTitles(ctx context.Context) error {
	var in []domain.ImportTitle
	for _, t := range c.plan.Titles {
		if !c.importable(t) {
			if t.Status != arrimport.TitleSplit {
				c.summary.SkippedTitles = append(c.summary.SkippedTitles, t.Name)
			}
			continue
		}
		title := domain.ImportTitle{
			Source: t.Source, Kind: t.Kind, Tmdb: t.Tmdb, External: t.External, Profile: c.profiles[t.Profile],
			Monitored: t.Monitored, MonitorNewSeasons: t.MonitorNewSeasons, AddedAt: t.AddedAt, Episodes: []domain.ImportEpisode{},
		}
		if t.EpisodeGroup != "" {
			group := t.EpisodeGroup
			title.EpisodeGroup = &group
		}
		if c.options.ImportAliases {
			title.Aliases = t.Aliases
		}
		for _, e := range t.Episodes {
			if e.Mapped {
				title.Episodes = append(title.Episodes, domain.ImportEpisode{Source: e.Source, Season: e.Season, Number: e.Number, Monitored: e.Monitored})
			}
		}
		in = append(in, title)
	}
	err := batches(ctx, c, arrimport.StepTitles, in, titleBatch, func(batch []domain.ImportTitle) error {
		got, err := c.importers.Catalog.ImportTitles(ctx, batch)
		for source, id := range got.Titles {
			c.titles[source] = id
		}
		for source, id := range got.Episodes {
			c.episodes[source] = id
		}
		return err
	})
	c.summary.Imported[arrimport.StepTitles] = len(c.titles)
	return err
}

// titleOf resolves a record's title: the title holding its first imported episode, else the title itself,
// else the first part a split series became.
func (c *committer) titleOf(title domain.SourceKey, episodes []domain.SourceKey) (domain.TitleID, bool) {
	for _, t := range c.plan.Titles {
		if t.Source != title && t.SplitFrom != title {
			continue
		}
		for _, e := range t.Episodes {
			if e.Mapped && slices.Contains(episodes, e.Source) {
				if id, ok := c.titles[t.Source]; ok {
					return id, true
				}
			}
		}
	}
	if id, ok := c.titles[title]; ok {
		return id, true
	}
	for _, t := range c.plan.Titles {
		if t.SplitFrom == title {
			if id, ok := c.titles[t.Source]; ok {
				return id, true
			}
		}
	}
	return "", false
}

func (c *committer) episodeIDs(sources []domain.SourceKey) []domain.EpisodeID {
	ids := []domain.EpisodeID{}
	for _, source := range sources {
		if id, ok := c.episodes[source]; ok {
			ids = append(ids, id)
		}
	}
	return ids
}

// commitRoots imports the root folders that hold an imported title; unused ones aren't needed.
func (c *committer) commitRoots(ctx context.Context) error {
	var in []domain.ImportRootFolder
	for _, r := range c.plan.Roots {
		used := slices.ContainsFunc(c.plan.Titles, func(t arrimport.PlannedTitle) bool {
			_, imported := c.titles[t.Source]
			return imported && t.App == r.App && arrimport.HasPathPrefix(t.Path, r.Path)
		})
		if used {
			in = append(in, domain.ImportRootFolder{Source: r.Source, Kind: r.Kind, Path: r.Path})
		}
	}
	c.report(arrimport.StepRoots, 0, len(in))
	if err := c.importers.Library.ImportRootFolders(ctx, in); err != nil {
		return err
	}
	c.summary.Imported[arrimport.StepRoots] = len(in)
	c.report(arrimport.StepRoots, len(in), len(in))
	return nil
}

func (c *committer) commitFiles(ctx context.Context) error {
	var in []domain.ImportMediaFile
	for _, f := range c.plan.Files {
		title, ok := c.titleOf(f.Title, f.Episodes)
		episodes := c.episodeIDs(f.Episodes)
		switch {
		case !ok:
			continue
		case f.Missing:
			c.summary.MissingFiles = append(c.summary.MissingFiles, f.Path)
			continue
		case len(f.Episodes) > 0 && len(episodes) == 0:
			c.summary.UnmappedFiles = append(c.summary.UnmappedFiles, f.Path)
			continue
		}
		in = append(in, domain.ImportMediaFile{
			Source: f.Source, Title: title, Episodes: episodes, Path: f.Path, Size: f.Size, Quality: f.Quality,
			ReleaseName: f.ReleaseName, ReleaseGroup: f.ReleaseGroup, Languages: f.Languages, AddedAt: f.AddedAt,
			Rename: c.options.RenameFolders,
		})
	}
	imported := 0
	err := batches(ctx, c, arrimport.StepFiles, in, fileBatch, func(batch []domain.ImportMediaFile) error {
		got, err := c.importers.Library.ImportMediaFiles(ctx, batch)
		imported += len(got)
		return err
	})
	c.summary.Imported[arrimport.StepFiles] = imported
	return err
}

func (c *committer) commitBlocklist(ctx context.Context) error {
	var in []domain.ImportBlockedRelease
	for _, b := range c.plan.Blocklist {
		title, ok := c.titleOf(b.Title, b.Episodes)
		if !ok {
			continue
		}
		in = append(in, domain.ImportBlockedRelease{Source: b.Source, Title: title, InfoHash: b.InfoHash, ReleaseName: b.ReleaseName, Indexer: b.Indexer, At: b.At})
	}
	c.summary.Imported[arrimport.StepBlocklist] = len(in)
	return batches(ctx, c, arrimport.StepBlocklist, in, historyBatch, func(batch []domain.ImportBlockedRelease) error {
		return c.importers.Acquisition.ImportBlocklist(ctx, batch)
	})
}

func (c *committer) commitHistory(ctx context.Context) error {
	var in []domain.ImportTimelineEvent
	for _, h := range c.plan.History {
		title, ok := c.titleOf(h.Title, h.Episodes)
		if !ok {
			continue
		}
		in = append(in, domain.ImportTimelineEvent{
			Source: h.Source, Title: title, Episodes: c.episodeIDs(h.Episodes), Kind: h.Kind, ReleaseName: h.ReleaseName, Reason: h.Reason, At: h.At,
		})
	}
	c.summary.Imported[arrimport.StepHistory] = len(in)
	return batches(ctx, c, arrimport.StepHistory, in, historyBatch, func(batch []domain.ImportTimelineEvent) error {
		return c.importers.Activity.ImportTimeline(ctx, batch)
	})
}

// runTimeout is enough for a commit that copies files into renamed folders.
const runTimeout = 24 * time.Hour

// minSonarrMajor is the oldest Sonarr with custom formats and tmdbId.
const minSonarrMajor = 4

// Steps of a dry run, for its progress.
const (
	StepReading  = "READING"
	StepMatching = "MATCHING"
)

const interruptedError = "Magpie stopped while this was running. Start it again; finished work is kept."

var (
	ErrUnsupportedVersion = apperr.New(apperr.KindInvalid, "unsupported_version", "Magpie does not support this version")
	ErrAppUnreachable     = apperr.New(apperr.KindUnavailable, "arr_unreachable", "the app does not answer")
	ErrBusy               = apperr.New(apperr.KindConflict, "migration_busy", "the dry run or the commit is running")
	ErrNotReady           = apperr.New(apperr.KindConflict, "migration_not_ready", "the import is not ready for this step")
)

// ArrImportWorkflow runs the migration: it keeps the session, starts the dry run and commit jobs, and applies the
// user's review decisions.
type ArrImportWorkflow struct {
	db        *database.DB
	sessions  *repositories.ArrImportRepository
	events    *gusset.Events
	jobs      *gusset.Jobs
	clock     *gusset.Clock
	arr       arrimport.Arr
	tmdb      arrimport.TMDB
	disk      arrimport.Disk
	importers Importers

	mu   sync.Mutex
	live atomic.Pointer[arrimport.Progress]
}

// NewImporters gives the services that store the parts of an import.
func NewImporters(
	catalog *services.CatalogService, quality *services.QualityImportService, library *services.LibraryService, activity *services.ActivityService,
) Importers {
	return Importers{Catalog: catalog, Acquisition: quality, Library: library, Activity: activity}
}

func NewArrImportWorkflow(
	d *database.DB, sessions *repositories.ArrImportRepository, events *gusset.Events, jobs *gusset.Jobs, clock *gusset.Clock,
	arr arrimport.Arr, tmdb arrimport.TMDB, disk arrimport.Disk, importers Importers,
) *ArrImportWorkflow {
	return &ArrImportWorkflow{db: d, sessions: sessions, events: events, jobs: jobs, clock: clock, arr: arr, tmdb: tmdb, disk: disk, importers: importers}
}

// RegisterHandlers gives a run one attempt: a failed run shows in the wizard, and the user starts it again.
func (s *ArrImportWorkflow) RegisterHandlers(h *gusset.Handlers) {
	h.Job(s.run, gusset.HandlerOptions{Attempts: 1, Timeout: runTimeout, Workers: 1})
}

// State is the stored session with the running job's latest progress.
func (s *ArrImportWorkflow) State(ctx context.Context) (arrimport.Session, error) {
	session, err := s.sessions.Session(ctx)
	if live := s.live.Load(); err == nil && session.Running() && live != nil {
		session.Progress = *live
	}
	return session, err
}

// update changes the session in one transaction; refused while a job runs unless allowRunning.
func (s *ArrImportWorkflow) update(ctx context.Context, allowRunning bool, change func(ctx context.Context, session *arrimport.Session) error) (arrimport.Session, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var out arrimport.Session
	err := s.db.Write(ctx, func(ctx context.Context) error {
		session, err := s.sessions.Session(ctx)
		if err != nil {
			return err
		}
		if session.Running() && !allowRunning {
			return ErrBusy
		}
		if err := change(ctx, &session); err != nil {
			return err
		}
		out = session
		return s.sessions.SaveSession(ctx, session, s.clock.Now().UTC())
	})
	return out, err
}

// OnStart fails a run that a crash or a restart stopped, so the user can start it again.
func (s *ArrImportWorkflow) OnStart(ctx context.Context) error {
	_, err := s.update(ctx, true, func(ctx context.Context, session *arrimport.Session) error {
		switch session.Phase {
		case arrimport.PhaseDryRunning:
			session.Phase, session.Error = arrimport.PhaseDryRunFailed, interruptedError
		case arrimport.PhaseCommitting:
			session.Phase, session.Error = arrimport.PhaseCommitFailed, interruptedError
		}
		return nil
	})
	return err
}

// ConnectRequest connects or skips one app.
type ConnectRequest struct {
	App        arrimport.App
	Connection arrimport.Connection
	Skip       bool
}

// Connect checks an app's version and reads its root folders, or records that the user skipped it.
// Sonarr before 4.0 is refused.
func (s *ArrImportWorkflow) Connect(ctx context.Context, req ConnectRequest) (arrimport.Session, error) {
	source := arrimport.Source{App: req.App, Skipped: req.Skip, RootFolders: []string{}}
	if !req.Skip {
		req.Connection.URL = strings.TrimRight(strings.TrimSpace(req.Connection.URL), "/")
		status, err := s.arr.Status(ctx, req.App, req.Connection)
		if err != nil {
			return arrimport.Session{}, connectError(err)
		}
		if req.App == arrimport.AppSonarr && majorVersion(status.Version) < minSonarrMajor {
			return arrimport.Session{}, ErrUnsupportedVersion.With("Sonarr %s is too old. Magpie imports from Sonarr 4.0 or later", status.Version)
		}
		roots, err := s.arr.RootFolders(ctx, req.App, req.Connection)
		if err != nil {
			return arrimport.Session{}, connectError(err)
		}
		for _, r := range roots {
			source.RootFolders = append(source.RootFolders, r.Path)
		}
		source.Connection, source.Version = req.Connection, status.Version
	}
	return s.update(ctx, false, func(ctx context.Context, session *arrimport.Session) error {
		session.Sources = slices.DeleteFunc(session.Sources, func(src arrimport.Source) bool { return src.App == req.App })
		session.Sources = append(session.Sources, source)
		slices.SortFunc(session.Sources, func(a, b arrimport.Source) int {
			return slices.Index(arrimport.Apps, a.App) - slices.Index(arrimport.Apps, b.App)
		})
		session.Paths = slices.DeleteFunc(session.Paths, func(p arrimport.PathRewrite) bool { return p.App == req.App })
		for _, root := range source.RootFolders {
			session.Paths = append(session.Paths, arrimport.PathRewrite{App: req.App, From: root, To: root})
		}
		return nil
	})
}

// connectError shows the admin why an app did not accept the connection.
func connectError(err error) error {
	if errors.Is(err, arrimport.ErrArrUnauthorized) || errors.Is(err, arrimport.ErrArrUnreachable) || errors.Is(err, arrimport.ErrArrWrongApp) {
		return ErrAppUnreachable.With("%s", err)
	}
	return err
}

func majorVersion(version string) int {
	major, _, _ := strings.Cut(version, ".")
	n, err := strconv.Atoi(major)
	if err != nil {
		return 0
	}
	return n
}

// CheckPath says what the server can do with a folder.
func (s *ArrImportWorkflow) CheckPath(path string) arrimport.PathAccess {
	return s.disk.CheckFolder(path)
}

// SetPaths stores the rewrite of each root folder the apps listed.
func (s *ArrImportWorkflow) SetPaths(ctx context.Context, paths []arrimport.PathRewrite) (arrimport.Session, error) {
	return s.update(ctx, false, func(ctx context.Context, session *arrimport.Session) error {
		for i := range session.Paths {
			for _, p := range paths {
				if p.App == session.Paths[i].App && p.From == session.Paths[i].From {
					session.Paths[i].To = strings.TrimSpace(p.To)
				}
			}
		}
		return nil
	})
}

func (s *ArrImportWorkflow) SetCutover(ctx context.Context, confirmed bool) (arrimport.Session, error) {
	return s.update(ctx, false, func(ctx context.Context, session *arrimport.Session) error {
		session.CutoverConfirmed = confirmed
		return nil
	})
}

func (s *ArrImportWorkflow) SetOptions(ctx context.Context, options arrimport.Options) (arrimport.Session, error) {
	return s.update(ctx, false, func(ctx context.Context, session *arrimport.Session) error {
		session.Options = options
		return nil
	})
}

// RunMigration does the dry run or the commit of one run.
type RunMigration struct {
	RunID string          `json:"runId"`
	Phase arrimport.Phase `json:"phase"`
}

// StartDryRun queues a dry run. It may run again until the commit starts; a new one replaces the plan and
// the decisions made on it.
func (s *ArrImportWorkflow) StartDryRun(ctx context.Context) (arrimport.Session, error) {
	return s.update(ctx, false, func(ctx context.Context, session *arrimport.Session) error {
		if session.Phase == arrimport.PhaseDone || session.Phase == arrimport.PhaseCommitFailed {
			return ErrNotReady.With("the commit has started")
		}
		connected := slices.ContainsFunc(session.Sources, func(src arrimport.Source) bool { return !src.Skipped })
		if !connected {
			return ErrNotReady.With("connect Sonarr or Radarr first")
		}
		return s.queue(ctx, session, arrimport.PhaseDryRunning)
	})
}

// StartCommit queues the commit, or resumes a failed one.
func (s *ArrImportWorkflow) StartCommit(ctx context.Context) (arrimport.Session, error) {
	return s.update(ctx, false, func(ctx context.Context, session *arrimport.Session) error {
		if !session.CanCommit() {
			return ErrNotReady.With("run the dry run, settle every review queue and confirm the cutover first")
		}
		return s.queue(ctx, session, arrimport.PhaseCommitting)
	})
}

func (s *ArrImportWorkflow) queue(ctx context.Context, session *arrimport.Session, phase arrimport.Phase) error {
	session.Phase, session.RunID, session.Error, session.FailedStep = phase, domain.NewID[string](), "", ""
	session.Progress = arrimport.Progress{}
	return s.jobs.Enqueue(ctx, RunMigration{RunID: session.RunID, Phase: phase})
}

// Reset forgets the migration so it can start over. Whatever was committed stays.
func (s *ArrImportWorkflow) Reset(ctx context.Context) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.db.Write(ctx, func(ctx context.Context) error {
		session, err := s.sessions.Session(ctx)
		if err != nil {
			return err
		}
		if session.Running() {
			return ErrBusy
		}
		return s.sessions.DeleteSession(ctx)
	})
}

// Decide applies a review decision.
func (s *ArrImportWorkflow) Decide(ctx context.Context, d arrimport.Decision) (arrimport.Session, error) {
	return s.reviewing(ctx, func(session *arrimport.Session) error { return arrimport.Decide(ctx, s.tmdb, session.Plan, d) })
}

// SkipQueue settles every open item of a queue with its default.
func (s *ArrImportWorkflow) SkipQueue(ctx context.Context, queue arrimport.ReviewQueue) (arrimport.Session, error) {
	return s.reviewing(ctx, func(session *arrimport.Session) error { return arrimport.SkipQueue(session.Plan, queue) })
}

func (s *ArrImportWorkflow) reviewing(ctx context.Context, change func(*arrimport.Session) error) (arrimport.Session, error) {
	return s.update(ctx, false, func(ctx context.Context, session *arrimport.Session) error {
		if session.Phase != arrimport.PhaseReview || session.Plan == nil {
			return ErrNotReady.With("there is no dry run to review")
		}
		return change(session)
	})
}

// Search looks a title up on TMDB for the unmatched-titles queue.
func (s *ArrImportWorkflow) Search(ctx context.Context, kind domain.MediaKind, query string) ([]arrimport.TmdbCandidate, error) {
	found, err := s.tmdb.Search(ctx, strings.TrimSpace(query))
	if err != nil {
		return nil, err
	}
	return slices.DeleteFunc(found, func(c arrimport.TmdbCandidate) bool { return c.Kind != kind }), nil
}

// run does nothing for a job whose run was replaced, or that OnStart failed.
func (s *ArrImportWorkflow) run(ctx context.Context, job RunMigration) error {
	s.live.Store(nil)
	session, err := s.State(ctx)
	if err != nil || session.RunID != job.RunID || session.Phase != job.Phase {
		return err
	}
	if job.Phase == arrimport.PhaseDryRunning {
		return s.dryRun(ctx, session)
	}
	return s.commit(ctx, session)
}

func (s *ArrImportWorkflow) dryRun(ctx context.Context, session arrimport.Session) error {
	var libs []arrimport.ArrLibrary
	for _, src := range session.Sources {
		if src.Skipped {
			continue
		}
		lib, err := s.arr.Library(ctx, src.App, src.Connection, func(done, total int) {
			s.progress(ctx, session.Phase, StepReading+"_"+string(src.App), done, total)
		})
		if err != nil {
			return s.fail(ctx, session.RunID, arrimport.PhaseDryRunFailed, "", fmt.Errorf("reading %s: %w", arrimport.AppName(src.App), err))
		}
		lib.App = src.App
		libs = append(libs, lib)
	}
	planner := arrimport.NewPlanner(s.tmdb, s.disk, session.Paths, func(done, total int) {
		s.progress(ctx, session.Phase, StepMatching, done, total)
	}, s.clock.Now)
	plan, err := planner.Build(ctx, libs)
	if err != nil {
		return s.fail(ctx, session.RunID, arrimport.PhaseDryRunFailed, "", err)
	}
	_, err = s.update(context.WithoutCancel(ctx), true, func(ctx context.Context, current *arrimport.Session) error {
		if current.RunID != session.RunID {
			return nil
		}
		current.Plan, current.Phase, current.Summary = plan, arrimport.PhaseReview, nil
		return nil
	})
	s.emit(ctx, arrimport.PhaseReview, "", 0, 0)
	return err
}

func (s *ArrImportWorkflow) commit(ctx context.Context, session arrimport.Session) error {
	c := newCommitter(s.importers, session.Plan, session.Options, func(step arrimport.CommitStep, done, total int) {
		s.progress(ctx, session.Phase, string(step), done, total)
	})
	summary, err := c.run(ctx)
	if err != nil {
		var stepErr *StepError
		step := arrimport.CommitStep("")
		if errors.As(err, &stepErr) {
			step = stepErr.Step
		}
		return s.fail(ctx, session.RunID, arrimport.PhaseCommitFailed, step, err)
	}
	_, err = s.update(context.WithoutCancel(ctx), true, func(ctx context.Context, current *arrimport.Session) error {
		current.Phase, current.Summary = arrimport.PhaseDone, &summary
		return nil
	})
	s.emit(ctx, arrimport.PhaseDone, "", 0, 0)
	return err
}

// fail records why a run stopped, also when a shutdown stopped it, so the phase never stays running.
func (s *ArrImportWorkflow) fail(ctx context.Context, runID string, phase arrimport.Phase, step arrimport.CommitStep, cause error) error {
	message := cause.Error()
	if ctx.Err() != nil {
		message = interruptedError
	}
	slog.WarnContext(ctx, "migration stopped", "phase", phase, "step", step, "error", cause)
	_, err := s.update(context.WithoutCancel(ctx), true, func(ctx context.Context, current *arrimport.Session) error {
		if current.RunID != runID {
			return nil
		}
		current.Phase, current.Error, current.FailedStep = phase, message, step
		return nil
	})
	s.emit(ctx, phase, string(step), 0, 0)
	return errors.Join(cause, err)
}

// progress keeps the job's position in memory, since storing the session for every batch would rewrite
// the whole plan, and tells the wizard.
func (s *ArrImportWorkflow) progress(ctx context.Context, phase arrimport.Phase, step string, done, total int) {
	s.live.Store(&arrimport.Progress{Step: step, Done: done, Total: total})
	s.emit(ctx, phase, step, done, total)
}

// emit also works for a run that a shutdown stopped.
func (s *ArrImportWorkflow) emit(ctx context.Context, phase arrimport.Phase, step string, done, total int) {
	progressed := events.MigrationProgressed{Phase: string(phase), Step: step, Done: done, Total: total}
	if err := s.events.Publish(context.WithoutCancel(ctx), progressed); err != nil {
		slog.WarnContext(ctx, "the wizard does not see the migration progress", "error", err)
	}
}
