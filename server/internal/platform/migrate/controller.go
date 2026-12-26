package migrate

import (
	"context"
	"net/http"
	"slices"
	"strings"
	"time"

	"magpie/internal/domain"

	"github.com/bwees/gusset"
	"github.com/bwees/gusset/web"
)

const (
	connectTimeout = 5 * time.Minute // two calls to an app that can be slow
	decideTimeout  = 5 * time.Minute // TMDB is read again, one call for each season
)

type MigrationSource struct {
	App         App      `json:"app"`
	URL         string   `json:"url"`
	Version     string   `json:"version"`
	Skipped     bool     `json:"skipped"`
	RootFolders []string `json:"rootFolders"`
}

type MigrationPath struct {
	App    App        `json:"app"`
	From   string     `json:"from"`
	To     string     `json:"to"`
	Access PathAccess `json:"access"`
}

type MigrationProgress struct {
	Step  string `json:"step"`
	Done  int    `json:"done"`
	Total int    `json:"total"`
}

type MigrationOptions struct {
	RenameFolders bool `json:"renameFolders"`
	ImportAliases bool `json:"importAliases"`
}

// MigrationAppReport counts one app's titles by dry-run outcome.
type MigrationAppReport struct {
	App     App `json:"app"`
	Matched int `json:"matched"`
	Review  int `json:"review"`
	Skipped int `json:"skipped"`
}

type MigrationReport struct {
	Apps []MigrationAppReport `json:"apps"`
	// NumberingMismatches are series whose seasons differ from TMDB's aired order.
	NumberingMismatches int `json:"numberingMismatches"`
	UnmappedEpisodes    int `json:"unmappedEpisodes"`
	Formats             int `json:"formats"`
	FormatClashes       int `json:"formatClashes"`
	UntranslatedSpecs   int `json:"untranslatedSpecs"`
	// ReleaseProfileFormats are the formats release profiles became.
	ReleaseProfileFormats int      `json:"releaseProfileFormats"`
	Profiles              int      `json:"profiles"`
	ProfileClashes        int      `json:"profileClashes"`
	Files                 int      `json:"files"`
	MissingFiles          int      `json:"missingFiles"`
	BlocklistWithHash     int      `json:"blocklistWithHash"`
	BlocklistWithoutHash  int      `json:"blocklistWithoutHash"`
	History               int      `json:"history"`
	Warnings              []string `json:"warnings"`
}

type MigrationCandidate struct {
	Tmdb domain.TmdbID    `json:"tmdb"`
	Kind domain.MediaKind `json:"kind"`
	Name string           `json:"name"`
	Year int              `json:"year"`
}

type MigrationTitleReview struct {
	ID         string               `json:"id"`
	App        App                  `json:"app"`
	Kind       domain.MediaKind     `json:"kind"`
	Name       string               `json:"name"`
	Year       int                  `json:"year"`
	Candidates []MigrationCandidate `json:"candidates"`
	Decision   TitleDecision        `json:"decision"`
	Tmdb       []domain.TmdbID      `json:"tmdb"`
}

type MigrationSeasonCount struct {
	Season   int `json:"season"`
	Episodes int `json:"episodes"`
}

type MigrationGroupOption struct {
	ID    string  `json:"id"`
	Name  string  `json:"name"`
	Type  int     `json:"type"`
	Score float64 `json:"score"`
}

type MigrationNumberingReview struct {
	ID            string                 `json:"id"`
	Name          string                 `json:"name"`
	SonarrSeasons []MigrationSeasonCount `json:"sonarrSeasons"`
	TmdbSeasons   []MigrationSeasonCount `json:"tmdbSeasons"`
	Groups        []MigrationGroupOption `json:"groups"`
	Suggested     string                 `json:"suggested"`
	Decision      NumberingDecision      `json:"decision"`
	Group         string                 `json:"group"`
}

type MigrationClash struct {
	ID     string      `json:"id"`
	Kind   ClashKind   `json:"kind"`
	Name   string      `json:"name"`
	Sonarr []string    `json:"sonarr"`
	Radarr []string    `json:"radarr"`
	Choice ClashChoice `json:"choice"`
}

type MigrationSpecReview struct {
	ID         string       `json:"id"`
	FormatName string       `json:"formatName"`
	App        App          `json:"app"`
	SpecName   string       `json:"specName"`
	Kind       string       `json:"kind"`
	RawValue   string       `json:"rawValue"`
	Reason     string       `json:"reason"`
	Options    []string     `json:"options"`
	Decision   SpecDecision `json:"decision"`
	Value      string       `json:"value"`
}

type MigrationSeriesTypeReview struct {
	ID       string             `json:"id"`
	Name     string             `json:"name"`
	Type     string             `json:"type"`
	Decision SeriesTypeDecision `json:"decision"`
}

type MigrationQueueCount struct {
	Queue   ReviewQueue `json:"queue"`
	Total   int         `json:"total"`
	Pending int         `json:"pending"`
}

type MigrationReviews struct {
	Queues      []MigrationQueueCount       `json:"queues"`
	Titles      []MigrationTitleReview      `json:"titles"`
	Numbering   []MigrationNumberingReview  `json:"numbering"`
	Clashes     []MigrationClash            `json:"clashes"`
	Specs       []MigrationSpecReview       `json:"specs"`
	SeriesTypes []MigrationSeriesTypeReview `json:"seriesTypes"`
}

type MigrationSummaryStep struct {
	Step     CommitStep `json:"step"`
	Imported int        `json:"imported"`
}

type MigrationSummary struct {
	Steps         []MigrationSummaryStep `json:"steps"`
	SkippedTitles []string               `json:"skippedTitles"`
	MissingFiles  []string               `json:"missingFiles"`
	UnmappedFiles []string               `json:"unmappedFiles"`
}

// MigrationResponse is the whole Sonarr/Radarr import as the wizard shows it. API keys are never sent back.
type MigrationResponse struct {
	Phase            Phase             `json:"phase"`
	Sources          []MigrationSource `json:"sources"`
	Paths            []MigrationPath   `json:"paths"`
	CutoverConfirmed bool              `json:"cutoverConfirmed"`
	Options          MigrationOptions  `json:"options"`
	Progress         MigrationProgress `json:"progress"`
	Error            string            `json:"error"`
	FailedStep       string            `json:"failedStep"`
	CanCommit        bool              `json:"canCommit"`
	// Report and Reviews are set once a dry run finished; Summary once the commit did.
	Report  *MigrationReport  `json:"report,omitzero"`
	Reviews *MigrationReviews `json:"reviews,omitzero"`
	Summary *MigrationSummary `json:"summary,omitzero"`
}

type MigrationConnectRequest struct {
	App    App    `json:"app"`
	URL    string `json:"url,omitzero"`
	APIKey string `json:"apiKey,omitzero"`
	// Skip leaves the app out of the import.
	Skip bool `json:"skip,omitzero"`
}

type MigrationPathRequest struct {
	App  App    `json:"app"`
	From string `json:"from"`
	To   string `json:"to,omitzero"`
}

type MigrationPathsRequest struct {
	Paths []MigrationPathRequest `json:"paths"`
}

type MigrationPathCheckRequest struct {
	Path string `json:"path,omitzero"`
}

type MigrationPathCheck struct {
	Path   string     `json:"path"`
	Access PathAccess `json:"access"`
}

type MigrationCutoverRequest struct {
	Confirmed bool `json:"confirmed,omitzero"`
}

type MigrationOptionsRequest struct {
	RenameFolders bool `json:"renameFolders,omitzero"`
	ImportAliases bool `json:"importAliases,omitzero"`
}

// MigrationDecisionRequest settles one review item; only the fields of its queue are read.
type MigrationDecisionRequest struct {
	Queue      ReviewQueue        `json:"queue"`
	ID         string             `json:"id"`
	Title      TitleDecision      `json:"title,omitzero"`
	Tmdb       []domain.TmdbID    `json:"tmdb,omitzero"`
	Numbering  NumberingDecision  `json:"numbering,omitzero"`
	Group      string             `json:"group,omitzero"`
	Clash      ClashChoice        `json:"clash,omitzero"`
	Spec       SpecDecision       `json:"spec,omitzero"`
	Value      string             `json:"value,omitzero"`
	SeriesType SeriesTypeDecision `json:"seriesType,omitzero"`
}

type MigrationSkipQueueRequest struct {
	Queue ReviewQueue `json:"queue"`
}

type MigrationSearchRequest struct {
	Kind  domain.MediaKind `query:"kind" required:"true"`
	Query string           `query:"q" required:"true" doc:"Search text"`
}

type Controller struct {
	service *Service
}

func NewController(s *Service) *Controller {
	return &Controller{service: s}
}

func (c *Controller) RegisterRoutes(r *web.Router) {
	admin := web.Needs(domain.PermissionAdmin)
	r.Get("/platform/migration", c.get, web.Route{Access: admin, ID: "getMigration", Summary: "The Sonarr/Radarr import: connections, paths, dry-run report, review queues and summary (admin)"})
	r.Delete("/platform/migration", c.reset, web.Route{Access: admin, ID: "resetMigration", Summary: "Forget the import to start over; anything committed stays (admin)"})
	r.Put("/platform/migration/connections", c.connect, web.Route{Access: admin, ID: "connectMigrationSource", Summary: "Connect or skip Sonarr or Radarr; checks the version (Sonarr ≥ 4.0) and reads its root folders (admin)", Timeout: connectTimeout})
	r.Put("/platform/migration/paths", c.setPaths, web.Route{Access: admin, ID: "setMigrationPaths", Summary: "Set where each app's root folder is as the server sees it (admin)"})
	r.Post("/platform/migration/paths/check", c.checkPath, web.Route{Access: admin, Status: http.StatusOK, ID: "checkMigrationPath", Summary: "Check that the server can read and write a folder (admin)"})
	r.Put("/platform/migration/cutover", c.setCutover, web.Route{Access: admin, ID: "setMigrationCutover", Summary: "Confirm the manual cutover checklist; Commit needs it (admin)"})
	r.Put("/platform/migration/options", c.setOptions, web.Route{Access: admin, ID: "setMigrationOptions", Summary: "Choose folder renames and alias import (admin)"})
	r.Post("/platform/migration/dry-run", c.dryRun, web.Route{Access: admin, Status: http.StatusAccepted, ID: "startMigrationDryRun", Summary: "Read both apps and plan the import without writing anything; runs in the background (admin)"})
	r.Post("/platform/migration/reviews", c.decide, web.Route{Access: admin, Status: http.StatusOK, ID: "decideMigrationReview", Summary: "Settle one review item (admin)", Timeout: decideTimeout})
	r.Post("/platform/migration/reviews/skip", c.skip, web.Route{Access: admin, Status: http.StatusOK, ID: "skipMigrationReviewQueue", Summary: "Settle every open item of a queue with its default (admin)"})
	r.Get("/platform/migration/search", c.search, web.Route{Access: admin, ID: "searchMigrationTitle", Summary: "Search TMDB for a title to match an unmatched one to (admin)"})
	r.Post("/platform/migration/commit", c.commit, web.Route{Access: admin, Status: http.StatusAccepted, ID: "startMigrationCommit", Summary: "Import the plan, or resume a failed commit; runs in the background (admin)"})
}

func (c *Controller) get(ctx context.Context, _ gusset.None) (MigrationResponse, error) {
	return c.respond(c.service.State(ctx))
}

func (c *Controller) reset(ctx context.Context, _ gusset.None) (gusset.None, error) {
	return gusset.None{}, c.service.Reset(ctx)
}

func (c *Controller) connect(ctx context.Context, in MigrationConnectRequest) (MigrationResponse, error) {
	return c.respond(c.service.Connect(ctx, ConnectRequest{App: in.App, Connection: Connection{URL: in.URL, APIKey: in.APIKey}, Skip: in.Skip}))
}

func (c *Controller) setPaths(ctx context.Context, in MigrationPathsRequest) (MigrationResponse, error) {
	paths := make([]PathRewrite, 0, len(in.Paths))
	for _, p := range in.Paths {
		paths = append(paths, PathRewrite(p))
	}
	return c.respond(c.service.SetPaths(ctx, paths))
}

func (c *Controller) checkPath(_ context.Context, in MigrationPathCheckRequest) (MigrationPathCheck, error) {
	path := strings.TrimSpace(in.Path)
	return MigrationPathCheck{Path: path, Access: c.service.CheckPath(path)}, nil
}

func (c *Controller) setCutover(ctx context.Context, in MigrationCutoverRequest) (MigrationResponse, error) {
	return c.respond(c.service.SetCutover(ctx, in.Confirmed))
}

func (c *Controller) setOptions(ctx context.Context, in MigrationOptionsRequest) (MigrationResponse, error) {
	return c.respond(c.service.SetOptions(ctx, Options(in)))
}

func (c *Controller) dryRun(ctx context.Context, _ gusset.None) (MigrationResponse, error) {
	return c.respond(c.service.StartDryRun(ctx))
}

func (c *Controller) decide(ctx context.Context, in MigrationDecisionRequest) (MigrationResponse, error) {
	return c.respond(c.service.Decide(ctx, Decision(in)))
}

func (c *Controller) skip(ctx context.Context, in MigrationSkipQueueRequest) (MigrationResponse, error) {
	return c.respond(c.service.SkipQueue(ctx, in.Queue))
}

func (c *Controller) search(ctx context.Context, in MigrationSearchRequest) ([]MigrationCandidate, error) {
	found, err := c.service.Search(ctx, in.Kind, in.Query)
	return candidates(found), err
}

func (c *Controller) commit(ctx context.Context, _ gusset.None) (MigrationResponse, error) {
	return c.respond(c.service.StartCommit(ctx))
}

func (c *Controller) respond(s Session, err error) (MigrationResponse, error) {
	if err != nil {
		return MigrationResponse{}, err
	}
	return c.response(s), nil
}

func (c *Controller) response(s Session) MigrationResponse {
	r := MigrationResponse{
		Phase: s.Phase, CutoverConfirmed: s.CutoverConfirmed,
		Options:  MigrationOptions(s.Options),
		Progress: MigrationProgress(s.Progress), Error: s.Error, FailedStep: string(s.FailedStep), CanCommit: s.CanCommit(),
	}
	for _, src := range s.Sources {
		r.Sources = append(r.Sources, MigrationSource{App: src.App, URL: src.Connection.URL, Version: src.Version, Skipped: src.Skipped, RootFolders: src.RootFolders})
	}
	for _, p := range s.Paths {
		r.Paths = append(r.Paths, MigrationPath{App: p.App, From: p.From, To: p.To, Access: c.service.CheckPath(p.To)})
	}
	if s.Plan != nil {
		report := reportOf(s.Plan)
		reviews := reviewsOf(s.Plan.Reviews)
		r.Report, r.Reviews = &report, &reviews
	}
	if s.Summary != nil {
		summary := summaryOf(*s.Summary)
		r.Summary = &summary
	}
	return r
}

func reportOf(p *Plan) MigrationReport {
	r := MigrationReport{Warnings: p.Warnings, Formats: len(p.Formats), Profiles: len(p.Profiles), Files: len(p.Files), History: len(p.History)}
	for _, app := range Apps {
		row := MigrationAppReport{App: app}
		for _, t := range p.Titles {
			if t.App != app || t.SplitFrom != "" {
				continue
			}
			switch t.Status {
			case TitleMatched, TitleSplit:
				row.Matched++
			case TitleInReview:
				row.Review++
			case TitleSkipped:
				row.Skipped++
			}
		}
		r.Apps = append(r.Apps, row)
	}
	r.NumberingMismatches = len(p.Reviews.Numbering)
	for _, t := range p.Titles {
		if t.Status != TitleMatched {
			continue
		}
		for _, e := range t.Episodes {
			if !e.Mapped {
				r.UnmappedEpisodes++
			}
		}
	}
	for _, c := range p.Reviews.Clashes {
		if c.Kind == ClashFormat {
			r.FormatClashes++
		} else {
			r.ProfileClashes++
		}
	}
	r.UntranslatedSpecs = len(p.Reviews.Specs)
	for _, f := range p.Formats {
		if strings.Contains(string(f.Source), keySeparator+recordReleaseProfile+keySeparator) {
			r.ReleaseProfileFormats++
		}
	}
	for _, f := range p.Files {
		if f.Missing {
			r.MissingFiles++
		}
	}
	for _, b := range p.Blocklist {
		if b.InfoHash != "" {
			r.BlocklistWithHash++
		} else {
			r.BlocklistWithoutHash++
		}
	}
	return r
}

func candidates(found []TmdbCandidate) []MigrationCandidate {
	out := make([]MigrationCandidate, 0, len(found))
	for _, c := range found {
		out = append(out, MigrationCandidate(c))
	}
	return out
}

func seasonRows(counts map[int]int) []MigrationSeasonCount {
	out := make([]MigrationSeasonCount, 0, len(counts))
	for season, episodes := range counts {
		out = append(out, MigrationSeasonCount{Season: season, Episodes: episodes})
	}
	slices.SortFunc(out, func(a, b MigrationSeasonCount) int { return a.Season - b.Season })
	return out
}

func reviewsOf(r Reviews) MigrationReviews {
	var out MigrationReviews
	pending := r.Pending()
	totals := map[ReviewQueue]int{
		QueueTitles: len(r.Titles), QueueNumbering: len(r.Numbering), QueueClashes: len(r.Clashes),
		QueueSpecs: len(r.Specs), QueueSeriesTypes: len(r.SeriesTypes),
	}
	for _, q := range ReviewQueues {
		out.Queues = append(out.Queues, MigrationQueueCount{Queue: q, Total: totals[q], Pending: pending[q]})
	}
	for _, t := range r.Titles {
		out.Titles = append(out.Titles, MigrationTitleReview{
			ID: t.ID, App: t.App, Kind: t.Kind, Name: t.Name, Year: t.Year, Candidates: candidates(t.Candidates),
			Decision: t.Decision, Tmdb: t.Tmdb,
		})
	}
	for _, n := range r.Numbering {
		groups := make([]MigrationGroupOption, 0, len(n.Groups))
		for _, g := range n.Groups {
			groups = append(groups, MigrationGroupOption(g))
		}
		out.Numbering = append(out.Numbering, MigrationNumberingReview{
			ID: n.ID, Name: n.Name, SonarrSeasons: seasonRows(n.SonarrSeasons), TmdbSeasons: seasonRows(n.TmdbSeasons),
			Groups: groups, Suggested: n.Suggested, Decision: n.Decision, Group: n.Group,
		})
	}
	for _, c := range r.Clashes {
		out.Clashes = append(out.Clashes, MigrationClash(c))
	}
	for _, s := range r.Specs {
		out.Specs = append(out.Specs, MigrationSpecReview{
			ID: s.ID, FormatName: s.FormatName, App: s.App, SpecName: s.SpecName, Kind: string(s.Kind), RawValue: s.RawValue,
			Reason: s.Reason, Options: s.Options, Decision: s.Decision, Value: s.Value,
		})
	}
	for _, s := range r.SeriesTypes {
		out.SeriesTypes = append(out.SeriesTypes, MigrationSeriesTypeReview(s))
	}
	return out
}

func summaryOf(s Summary) MigrationSummary {
	out := MigrationSummary{SkippedTitles: s.SkippedTitles, MissingFiles: s.MissingFiles, UnmappedFiles: s.UnmappedFiles}
	for _, step := range CommitSteps {
		out.Steps = append(out.Steps, MigrationSummaryStep{Step: step, Imported: s.Imported[step]})
	}
	return out
}
