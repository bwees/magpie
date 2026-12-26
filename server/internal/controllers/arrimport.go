package controllers

import (
	"context"
	"net/http"
	"slices"
	"strings"
	"time"

	"magpie/internal/arrimport"
	"magpie/internal/domain"
	"magpie/internal/dtos"
	"magpie/internal/workflows"

	"github.com/bwees/gusset"
	"github.com/bwees/gusset/web"
)

const (
	connectTimeout = 5 * time.Minute // two calls to an app that can be slow
	decideTimeout  = 5 * time.Minute // TMDB is read again, one call for each season
)

type ArrImportController struct {
	service *workflows.ArrImportWorkflow
}

func NewArrImportController(s *workflows.ArrImportWorkflow) *ArrImportController {
	return &ArrImportController{service: s}
}

func (c *ArrImportController) RegisterRoutes(r *web.Router) {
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

func (c *ArrImportController) get(ctx context.Context, _ gusset.None) (dtos.MigrationResponse, error) {
	return c.respond(c.service.State(ctx))
}

func (c *ArrImportController) reset(ctx context.Context, _ gusset.None) (gusset.None, error) {
	return gusset.None{}, c.service.Reset(ctx)
}

func (c *ArrImportController) connect(ctx context.Context, in dtos.MigrationConnectRequest) (dtos.MigrationResponse, error) {
	return c.respond(c.service.Connect(ctx, workflows.ConnectRequest{App: in.App, Connection: arrimport.Connection{URL: in.URL, APIKey: in.APIKey}, Skip: in.Skip}))
}

func (c *ArrImportController) setPaths(ctx context.Context, in dtos.MigrationPathsRequest) (dtos.MigrationResponse, error) {
	paths := make([]arrimport.PathRewrite, 0, len(in.Paths))
	for _, p := range in.Paths {
		paths = append(paths, arrimport.PathRewrite(p))
	}
	return c.respond(c.service.SetPaths(ctx, paths))
}

func (c *ArrImportController) checkPath(_ context.Context, in dtos.MigrationPathCheckRequest) (dtos.MigrationPathCheck, error) {
	path := strings.TrimSpace(in.Path)
	return dtos.MigrationPathCheck{Path: path, Access: c.service.CheckPath(path)}, nil
}

func (c *ArrImportController) setCutover(ctx context.Context, in dtos.MigrationCutoverRequest) (dtos.MigrationResponse, error) {
	return c.respond(c.service.SetCutover(ctx, in.Confirmed))
}

func (c *ArrImportController) setOptions(ctx context.Context, in dtos.MigrationOptionsRequest) (dtos.MigrationResponse, error) {
	return c.respond(c.service.SetOptions(ctx, arrimport.Options(in)))
}

func (c *ArrImportController) dryRun(ctx context.Context, _ gusset.None) (dtos.MigrationResponse, error) {
	return c.respond(c.service.StartDryRun(ctx))
}

func (c *ArrImportController) decide(ctx context.Context, in dtos.MigrationDecisionRequest) (dtos.MigrationResponse, error) {
	return c.respond(c.service.Decide(ctx, arrimport.Decision(in)))
}

func (c *ArrImportController) skip(ctx context.Context, in dtos.MigrationSkipQueueRequest) (dtos.MigrationResponse, error) {
	return c.respond(c.service.SkipQueue(ctx, in.Queue))
}

func (c *ArrImportController) search(ctx context.Context, in dtos.MigrationSearchRequest) ([]dtos.MigrationCandidate, error) {
	found, err := c.service.Search(ctx, in.Kind, in.Query)
	return candidates(found), err
}

func (c *ArrImportController) commit(ctx context.Context, _ gusset.None) (dtos.MigrationResponse, error) {
	return c.respond(c.service.StartCommit(ctx))
}

func (c *ArrImportController) respond(s arrimport.Session, err error) (dtos.MigrationResponse, error) {
	if err != nil {
		return dtos.MigrationResponse{}, err
	}
	return c.response(s), nil
}

func (c *ArrImportController) response(s arrimport.Session) dtos.MigrationResponse {
	r := dtos.MigrationResponse{
		Phase: s.Phase, CutoverConfirmed: s.CutoverConfirmed,
		Options:  dtos.MigrationOptions(s.Options),
		Progress: dtos.MigrationProgress(s.Progress), Error: s.Error, FailedStep: string(s.FailedStep), CanCommit: s.CanCommit(),
	}
	for _, src := range s.Sources {
		r.Sources = append(r.Sources, dtos.MigrationSource{App: src.App, URL: src.Connection.URL, Version: src.Version, Skipped: src.Skipped, RootFolders: src.RootFolders})
	}
	for _, p := range s.Paths {
		r.Paths = append(r.Paths, dtos.MigrationPath{App: p.App, From: p.From, To: p.To, Access: c.service.CheckPath(p.To)})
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

func reportOf(p *arrimport.Plan) dtos.MigrationReport {
	r := dtos.MigrationReport{Warnings: p.Warnings, Formats: len(p.Formats), Profiles: len(p.Profiles), Files: len(p.Files), History: len(p.History)}
	for _, app := range arrimport.Apps {
		row := dtos.MigrationAppReport{App: app}
		for _, t := range p.Titles {
			if t.App != app || t.SplitFrom != "" {
				continue
			}
			switch t.Status {
			case arrimport.TitleMatched, arrimport.TitleSplit:
				row.Matched++
			case arrimport.TitleInReview:
				row.Review++
			case arrimport.TitleSkipped:
				row.Skipped++
			}
		}
		r.Apps = append(r.Apps, row)
	}
	r.NumberingMismatches = len(p.Reviews.Numbering)
	for _, t := range p.Titles {
		if t.Status != arrimport.TitleMatched {
			continue
		}
		for _, e := range t.Episodes {
			if !e.Mapped {
				r.UnmappedEpisodes++
			}
		}
	}
	for _, c := range p.Reviews.Clashes {
		if c.Kind == arrimport.ClashFormat {
			r.FormatClashes++
		} else {
			r.ProfileClashes++
		}
	}
	r.UntranslatedSpecs = len(p.Reviews.Specs)
	for _, f := range p.Formats {
		if strings.Contains(string(f.Source), arrimport.KeySeparator+arrimport.RecordReleaseProfile+arrimport.KeySeparator) {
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

func candidates(found []arrimport.TmdbCandidate) []dtos.MigrationCandidate {
	out := make([]dtos.MigrationCandidate, 0, len(found))
	for _, c := range found {
		out = append(out, dtos.MigrationCandidate(c))
	}
	return out
}

func seasonRows(counts map[int]int) []dtos.MigrationSeasonCount {
	out := make([]dtos.MigrationSeasonCount, 0, len(counts))
	for season, episodes := range counts {
		out = append(out, dtos.MigrationSeasonCount{Season: season, Episodes: episodes})
	}
	slices.SortFunc(out, func(a, b dtos.MigrationSeasonCount) int { return a.Season - b.Season })
	return out
}

func reviewsOf(r arrimport.Reviews) dtos.MigrationReviews {
	var out dtos.MigrationReviews
	pending := r.Pending()
	totals := map[arrimport.ReviewQueue]int{
		arrimport.QueueTitles: len(r.Titles), arrimport.QueueNumbering: len(r.Numbering), arrimport.QueueClashes: len(r.Clashes),
		arrimport.QueueSpecs: len(r.Specs), arrimport.QueueSeriesTypes: len(r.SeriesTypes),
	}
	for _, q := range arrimport.ReviewQueues {
		out.Queues = append(out.Queues, dtos.MigrationQueueCount{Queue: q, Total: totals[q], Pending: pending[q]})
	}
	for _, t := range r.Titles {
		out.Titles = append(out.Titles, dtos.MigrationTitleReview{
			ID: t.ID, App: t.App, Kind: t.Kind, Name: t.Name, Year: t.Year, Candidates: candidates(t.Candidates),
			Decision: t.Decision, Tmdb: t.Tmdb,
		})
	}
	for _, n := range r.Numbering {
		groups := make([]dtos.MigrationGroupOption, 0, len(n.Groups))
		for _, g := range n.Groups {
			groups = append(groups, dtos.MigrationGroupOption(g))
		}
		out.Numbering = append(out.Numbering, dtos.MigrationNumberingReview{
			ID: n.ID, Name: n.Name, SonarrSeasons: seasonRows(n.SonarrSeasons), TmdbSeasons: seasonRows(n.TmdbSeasons),
			Groups: groups, Suggested: n.Suggested, Decision: n.Decision, Group: n.Group,
		})
	}
	for _, c := range r.Clashes {
		out.Clashes = append(out.Clashes, dtos.MigrationClash(c))
	}
	for _, s := range r.Specs {
		out.Specs = append(out.Specs, dtos.MigrationSpecReview{
			ID: s.ID, FormatName: s.FormatName, App: s.App, SpecName: s.SpecName, Kind: string(s.Kind), RawValue: s.RawValue,
			Reason: s.Reason, Options: s.Options, Decision: s.Decision, Value: s.Value,
		})
	}
	for _, s := range r.SeriesTypes {
		out.SeriesTypes = append(out.SeriesTypes, dtos.MigrationSeriesTypeReview(s))
	}
	return out
}

func summaryOf(s arrimport.Summary) dtos.MigrationSummary {
	out := dtos.MigrationSummary{SkippedTitles: s.SkippedTitles, MissingFiles: s.MissingFiles, UnmappedFiles: s.UnmappedFiles}
	for _, step := range arrimport.CommitSteps {
		out.Steps = append(out.Steps, dtos.MigrationSummaryStep{Step: step, Imported: s.Imported[step]})
	}
	return out
}
