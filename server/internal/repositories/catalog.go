package repositories

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strings"

	"magpie/internal/database"
	"magpie/internal/database/models"
	"magpie/internal/domain"

	"github.com/bwees/gusset/apperr"
	"github.com/skudra-go/ant"
)

const (
	ExternalIDSourceTMDB   = "TMDB"
	ExternalIDSourceImport = "IMPORT"

	emptyJSONArray = "[]"
)

var (
	announcedEpisode = ant.And(ant.Eq(&models.Episodes.Released, false), ant.IsNotNull(&models.Episodes.AirDate))
	wantedEpisode    = ant.And(ant.Eq(&models.Episodes.Monitored, true), ant.Eq(&models.Episodes.Released, true))
)

// CatalogRepository stores the titles, episodes and images. Each query joins the transaction of ctx, so
// the service can read inside its own write transaction.
type CatalogRepository struct {
	db *database.DB
}

func NewCatalogRepository(d *database.DB) *CatalogRepository {
	return &CatalogRepository{db: d}
}

func (r *CatalogRepository) Title(ctx context.Context, id domain.TitleID) (domain.Title, error) {
	row, err := r.TitleRow(ctx, id)
	if err != nil {
		return domain.Title{}, err
	}
	return row.ToAPI()
}

func (r *CatalogRepository) TitleByTmdb(ctx context.Context, kind domain.MediaKind, id domain.TmdbID) (domain.Title, error) {
	row, err := r.TitleByTmdbRow(ctx, kind, id)
	if err != nil {
		return domain.Title{}, err
	}
	return row.ToAPI()
}

func (r *CatalogRepository) Titles(ctx context.Context, f domain.TitleFilter) ([]domain.Title, error) {
	rows, err := r.TitleRows(ctx, TitleQuery{Filter: f})
	if err != nil {
		return nil, err
	}
	titles := make([]domain.Title, 0, len(rows))
	for _, row := range rows {
		t, err := row.ToAPI()
		if err != nil {
			return nil, err
		}
		titles = append(titles, t)
	}
	return titles, nil
}

func (r *CatalogRepository) Episodes(ctx context.Context, title domain.TitleID) ([]domain.Episode, error) {
	if _, err := r.TitleRow(ctx, title); err != nil {
		return nil, err
	}
	rows, err := r.TitleEpisodes(ctx, title)
	if err != nil {
		return nil, err
	}
	return episodesToAPI(rows), nil
}

func (r *CatalogRepository) Episode(ctx context.Context, id domain.EpisodeID) (domain.Episode, error) {
	row, err := one(database.Tables(ctx, r.db).Episodes.Find(ctx, string(id)))
	return row.ToAPI(), named(err, domain.ErrEpisodeNotFound)
}

func (r *CatalogRepository) Wanted(ctx context.Context, title domain.TitleID) ([]domain.Episode, bool, error) {
	row, err := r.TitleRow(ctx, title)
	if err != nil {
		return nil, false, err
	}
	if domain.MediaKind(row.Kind) == domain.MediaKindMovie {
		return []domain.Episode{}, row.Monitored && row.Released, nil
	}
	if !row.Monitored {
		return []domain.Episode{}, false, nil
	}
	rows, err := r.episodeRows(ctx, wantedEpisode, ant.Eq(&models.Episodes.TitleID, string(title)))
	if err != nil {
		return nil, false, err
	}
	return episodesToAPI(rows), len(rows) > 0, nil
}

func (r *CatalogRepository) WantedEpisodeIDs(ctx context.Context, scopes []domain.WantedScope) (map[domain.TitleID][]domain.EpisodeID, error) {
	found := map[domain.TitleID][]domain.EpisodeID{}
	if len(scopes) == 0 {
		return found, nil
	}
	ids := make([]string, 0, len(scopes))
	for _, scope := range scopes {
		ids = append(ids, string(scope.Title))
	}
	titles, err := database.Tables(ctx, r.db).Titles.Where(ant.In(&models.Titles.ID, ids...)).All(ctx)
	if err != nil {
		return nil, err
	}
	var monitoredSeries []string
	for _, t := range titles {
		found[domain.TitleID(t.ID)] = []domain.EpisodeID{}
		if domain.MediaKind(t.Kind) == domain.MediaKindSeries && t.Monitored {
			monitoredSeries = append(monitoredSeries, t.ID)
		}
	}
	if len(monitoredSeries) == 0 {
		return found, nil
	}
	rows, err := r.episodeRows(ctx, wantedEpisode, ant.In(&models.Episodes.TitleID, monitoredSeries...))
	if err != nil {
		return nil, err
	}
	seasons := map[domain.TitleID][]int{}
	for _, scope := range scopes {
		seasons[scope.Title] = scope.Seasons
	}
	for _, row := range rows {
		title := domain.TitleID(row.TitleID)
		if kept := seasons[title]; len(kept) > 0 && !slices.Contains(kept, row.SeasonNumber) {
			continue
		}
		found[title] = append(found[title], domain.EpisodeID(row.ID))
	}
	return found, nil
}

func (r *CatalogRepository) ImagePath(ctx context.Context, title domain.TitleID, kind string) (string, error) {
	row, err := one(database.Tables(ctx, r.db).Images.FindKey(ctx, string(title), kind))
	return row.LocalPath, named(err, domain.ErrImageNotFound)
}

func (r *CatalogRepository) WantedLanguages(ctx context.Context, title domain.TitleID) ([]domain.WantedLanguage, error) {
	row, err := r.TitleRow(ctx, title)
	if err != nil {
		return nil, err
	}
	override, err := row.OverrideLanguages()
	if err != nil || override != nil {
		return override, err
	}
	return r.GlobalLanguages(ctx)
}

func (r *CatalogRepository) GlobalLanguages(ctx context.Context) ([]domain.WantedLanguage, error) {
	rows, err := database.Tables(ctx, r.db).Languages.OrderBy(&models.Languages.Position).All(ctx)
	if err != nil {
		return nil, err
	}
	langs := make([]domain.WantedLanguage, 0, len(rows))
	for _, row := range rows {
		langs = append(langs, domain.WantedLanguage{Language: domain.Language(row.Language), Forced: row.Forced, HearingImpaired: row.HearingImpaired})
	}
	return langs, nil
}

// SeriesSummary is what a series row on the TV page shows besides the Title itself.
type SeriesSummary struct {
	// Seasons counts the numbered seasons, without specials.
	Seasons int
	// WantedEpisodes counts the monitored, released episodes of a monitored series.
	WantedEpisodes int
	// Next is the first announced episode not yet released, nil when none is.
	Next *domain.Episode
}

type episodeCount struct {
	TitleID string
	Seasons int64
	Wanted  int64
}

var episodeCounts = ant.Fields[episodeCount]()

// SeriesSummaries summarises the listed series. Titles without episodes are absent.
func (r *CatalogRepository) SeriesSummaries(ctx context.Context, titles []domain.TitleID) (map[domain.TitleID]SeriesSummary, error) {
	summaries := map[domain.TitleID]SeriesSummary{}
	if len(titles) == 0 {
		return summaries, nil
	}
	ofTitles := ant.In(&models.Episodes.TitleID, texts[string](titles)...)
	episodes := database.Tables(ctx, r.db).Episodes.Where(ofTitles)
	counts, err := ant.Project[episodeCount](episodes.GroupBy(&models.Episodes.TitleID),
		ant.Into(&episodeCounts.TitleID, &models.Episodes.TitleID),
		ant.IntoExpr(&episodeCounts.Seasons, ant.CountDistinct(&models.Episodes.SeasonNumber).Filter(ant.Ne(&models.Episodes.SeasonNumber, domain.SpecialsSeason))),
		ant.IntoExpr(&episodeCounts.Wanted, ant.Count().Filter(wantedEpisode)),
	).All(ctx)
	if err != nil {
		return nil, err
	}
	for _, c := range counts {
		summaries[domain.TitleID(c.TitleID)] = SeriesSummary{Seasons: int(c.Seasons), WantedEpisodes: int(c.Wanted)}
	}
	upcoming, err := episodes.Where(announcedEpisode).OrderBy(&models.Episodes.TitleID).ThenBy(&models.Episodes.AirDate).
		ThenBy(&models.Episodes.SeasonNumber).ThenBy(&models.Episodes.EpisodeNumber).All(ctx)
	if err != nil {
		return nil, err
	}
	for _, row := range upcoming {
		title := domain.TitleID(row.TitleID)
		summary := summaries[title]
		if summary.Next == nil {
			next := row.ToAPI()
			summary.Next = &next
			summaries[title] = summary
		}
	}
	return summaries, nil
}

// TitleQuery is the HTTP list's filter: the title filter plus a name search and an order.
type TitleQuery struct {
	Filter domain.TitleFilter
	// Search matches the name, original name or an alias, case-insensitively.
	Search string
	Sort   domain.TitleSort
	// SeriesStatus keeps series with this api.SeriesStatus*; "" keeps every Title.
	SeriesStatus string
}

func (r *CatalogRepository) TitleRow(ctx context.Context, id domain.TitleID) (models.TitleRow, error) {
	row, err := one(database.Tables(ctx, r.db).Titles.Find(ctx, string(id)))
	return row, named(err, domain.ErrTitleNotFound)
}

func (r *CatalogRepository) TitleByTmdbRow(ctx context.Context, kind domain.MediaKind, id domain.TmdbID) (models.TitleRow, error) {
	row, err := one(database.Tables(ctx, r.db).Titles.Where(ant.Eq(&models.Titles.Kind, string(kind)), ant.Eq(&models.Titles.TmdbID, int64(id))).First(ctx))
	return row, named(err, domain.ErrTitleNotFound)
}

func (r *CatalogRepository) TitleRows(ctx context.Context, q TitleQuery) ([]models.TitleRow, error) {
	query := database.Tables(ctx, r.db).Titles.Query()
	if q.Filter.Kind != nil {
		query = query.Where(ant.Eq(&models.Titles.Kind, string(*q.Filter.Kind)))
	}
	if q.Filter.Monitored != nil {
		query = query.Where(ant.Eq(&models.Titles.Monitored, *q.Filter.Monitored))
	}
	if q.Filter.Released != nil {
		query = query.Where(ant.Eq(&models.Titles.Released, *q.Filter.Released))
	}
	if len(q.Filter.IDs) > 0 {
		query = query.Where(ant.In(&models.Titles.ID, texts[string](q.Filter.IDs)...))
	}
	if q.SeriesStatus != "" {
		query = query.Where(ant.Eq(&models.Titles.SeriesStatus, q.SeriesStatus))
	}
	if search := strings.TrimSpace(q.Search); search != "" {
		query = query.Where(ant.Or(
			ant.Contains(&models.Titles.Name, search),
			ant.Contains(&models.Titles.OriginalName, search),
			ant.Contains(&models.Titles.Aliases, search),
		))
	}
	return all(query.Order(r.titleOrder(ctx, q.Sort)...).All(ctx))
}

func (r *CatalogRepository) titleOrder(ctx context.Context, sort domain.TitleSort) []ant.Sort {
	name, year, id := ant.Collate(&models.Titles.Name, ignoreCase).Asc(), ant.F(&models.Titles.Year), ant.F(&models.Titles.ID).Asc()
	switch sort {
	case domain.TitleSortAdded:
		return []ant.Sort{ant.F(&models.Titles.AddedAt).Desc(), id}
	case domain.TitleSortYear:
		return []ant.Sort{year.Desc(), name, id}
	case domain.TitleSortNextAiring:
		// The title with the soonest announced episode is first. Titles without one follow by name.
		episodes := database.Tables(ctx, r.db).Episodes.Where(announcedEpisode, ant.EqCol(&models.Episodes.TitleID, &models.Titles.ID))
		next := ant.SubExpr(episodes, ant.Min(&models.Episodes.AirDate)).Expr()
		return []ant.Sort{next.Asc().NullsLast(), name, year.Asc(), id}
	}
	return []ant.Sort{name, year.Asc(), id}
}

func (r *CatalogRepository) episodeRows(ctx context.Context, conditions ...ant.Cond) ([]models.EpisodeRow, error) {
	return all(database.Tables(ctx, r.db).Episodes.Where(conditions...).OrderBy(&models.Episodes.SeasonNumber).ThenBy(&models.Episodes.EpisodeNumber).All(ctx))
}

func (r *CatalogRepository) TitleEpisodes(ctx context.Context, title domain.TitleID) ([]models.EpisodeRow, error) {
	return r.episodeRows(ctx, ant.Eq(&models.Episodes.TitleID, string(title)))
}

func (r *CatalogRepository) EpisodeRow(ctx context.Context, title domain.TitleID, id domain.EpisodeID) (models.EpisodeRow, error) {
	row, err := one(database.Tables(ctx, r.db).Episodes.Where(ant.Eq(&models.Episodes.TitleID, string(title)), ant.Eq(&models.Episodes.ID, string(id))).First(ctx))
	return row, named(err, domain.ErrEpisodeNotFound)
}

// AiredUnreleased lists episodes with an air date that the release clock hasn't released yet.
func (r *CatalogRepository) AiredUnreleased(ctx context.Context) ([]models.EpisodeRow, error) {
	return all(database.Tables(ctx, r.db).Episodes.Where(announcedEpisode).OrderBy(&models.Episodes.TitleID).
		ThenBy(&models.Episodes.SeasonNumber).ThenBy(&models.Episodes.EpisodeNumber).All(ctx))
}

func (r *CatalogRepository) SaveEpisodes(ctx context.Context, rows []models.EpisodeRow) error {
	return only(database.Tables(ctx, r.db).Episodes.InsertMany(ctx, ant.Pointers(rows), ant.WithConflict(ant.OnConflict(&models.Episodes.ID))))
}

func (r *CatalogRepository) SeasonRows(ctx context.Context, title domain.TitleID) ([]models.SeasonRow, error) {
	return all(database.Tables(ctx, r.db).Seasons.Where(ant.Eq(&models.Seasons.TitleID, string(title))).OrderBy(&models.Seasons.Number).All(ctx))
}

func (r *CatalogRepository) Season(ctx context.Context, title domain.TitleID, number int) (models.SeasonRow, error) {
	row, err := one(database.Tables(ctx, r.db).Seasons.Where(ant.Eq(&models.Seasons.TitleID, string(title)), ant.Eq(&models.Seasons.Number, number)).First(ctx))
	return row, named(err, domain.ErrSeasonNotFound)
}

func (r *CatalogRepository) SaveSeason(ctx context.Context, row models.SeasonRow) error {
	return only(database.Tables(ctx, r.db).Seasons.Upsert(ctx, &row, ant.OnConflict(&models.Seasons.ID)))
}

// ReplaceSeasons swaps a Title's season rows for rows.
func (r *CatalogRepository) ReplaceSeasons(ctx context.Context, title domain.TitleID, rows []models.SeasonRow) error {
	seasons := &database.Tables(ctx, r.db).Seasons
	if _, err := seasons.Where(ant.Eq(&models.Seasons.TitleID, string(title))).Delete(ctx); err != nil {
		return err
	}
	return only(seasons.InsertMany(ctx, ant.Pointers(rows)))
}

// ReplaceGlobalLanguages stores langs as the global list, in order.
func (r *CatalogRepository) ReplaceGlobalLanguages(ctx context.Context, langs []domain.WantedLanguage) error {
	languages := &database.Tables(ctx, r.db).Languages
	if _, err := languages.AllRows().Delete(ctx); err != nil {
		return err
	}
	rows := make([]*models.LanguageRow, 0, len(langs))
	for position, lang := range langs {
		rows = append(rows, &models.LanguageRow{Position: position, Language: string(lang.Language), Forced: lang.Forced, HearingImpaired: lang.HearingImpaired})
	}
	return only(languages.InsertMany(ctx, rows))
}

func (r *CatalogRepository) ImageRows(ctx context.Context, title domain.TitleID) ([]models.ImageRow, error) {
	return all(database.Tables(ctx, r.db).Images.Where(ant.Eq(&models.Images.TitleID, string(title))).All(ctx))
}

// Tracked finds which TMDB items are already Titles.
func (r *CatalogRepository) Tracked(ctx context.Context, kind domain.MediaKind, ids []domain.TmdbID) (map[domain.TmdbID]domain.TitleID, error) {
	tmdb := make([]int64, 0, len(ids))
	for _, id := range ids {
		tmdb = append(tmdb, int64(id))
	}
	rows, err := database.Tables(ctx, r.db).Titles.Where(ant.Eq(&models.Titles.Kind, string(kind)), ant.In(&models.Titles.TmdbID, tmdb...)).All(ctx)
	if err != nil {
		return nil, err
	}
	found := make(map[domain.TmdbID]domain.TitleID, len(rows))
	for _, row := range rows {
		found[domain.TmdbID(row.TmdbID)] = domain.TitleID(row.ID)
	}
	return found, nil
}

func (r *CatalogRepository) CreateTitle(ctx context.Context, row models.TitleRow) error {
	return database.Tables(ctx, r.db).Titles.Insert(ctx, &row)
}

func (r *CatalogRepository) TitlesOnProfile(ctx context.Context, profile domain.ProfileID) ([]domain.TitleID, error) {
	ids, err := ant.Pluck(ctx, database.Tables(ctx, r.db).Titles.Where(ant.Eq(&models.Titles.ProfileID, string(profile))).OrderBy(&models.Titles.ID), &models.Titles.ID)
	return texts[domain.TitleID](ids), err
}

func (r *CatalogRepository) SaveTitle(ctx context.Context, row models.TitleRow) error {
	return only(database.Tables(ctx, r.db).Titles.Upsert(ctx, &row, ant.OnConflict(&models.Titles.ID)))
}

func (r *CatalogRepository) DeleteTitle(ctx context.Context, id domain.TitleID) error {
	return only(database.Tables(ctx, r.db).Titles.Where(ant.Eq(&models.Titles.ID, string(id))).Delete(ctx))
}

func (r *CatalogRepository) SaveImage(ctx context.Context, row models.ImageRow) error {
	return only(database.Tables(ctx, r.db).Images.Upsert(ctx, &row, ant.OnConflict(&models.Images.TitleID).And(ant.F(&models.Images.Kind))))
}

func (r *CatalogRepository) DeleteImage(ctx context.Context, title domain.TitleID, kind string) error {
	return only(database.Tables(ctx, r.db).Images.Where(ant.Eq(&models.Images.TitleID, string(title)), ant.Eq(&models.Images.Kind, kind)).Delete(ctx))
}

// ImportTargets maps the known sources to the ID of their title or episode.
func (r *CatalogRepository) ImportTargets(ctx context.Context, kind domain.ImportSourceKind, sources ...domain.SourceKey) (map[domain.SourceKey]string, error) {
	rows, err := database.Tables(ctx, r.db).ImportSources.Where(ant.In(&models.ImportSources.SourceKey, sources...), ant.Eq(&models.ImportSources.Kind, kind)).All(ctx)
	if err != nil {
		return nil, err
	}
	targets := make(map[domain.SourceKey]string, len(rows))
	for _, row := range rows {
		targets[row.SourceKey] = row.TargetID
	}
	return targets, nil
}

func (r *CatalogRepository) SaveImportSource(ctx context.Context, row models.ImportSourceRow) error {
	return only(database.Tables(ctx, r.db).ImportSources.Upsert(ctx, &row, ant.OnConflict(&models.ImportSources.SourceKey)))
}

// named gives missing for a row that is not there, and other errors as they are.
func named(err, missing error) error {
	if errors.Is(err, apperr.ErrNotFound) {
		return missing
	}
	return err
}

func texts[To, From ~string](values []From) []To {
	converted := make([]To, len(values))
	for i, value := range values {
		converted[i] = To(value)
	}
	return converted
}

func episodesToAPI(rows []models.EpisodeRow) []domain.Episode {
	episodes := make([]domain.Episode, 0, len(rows))
	for _, row := range rows {
		episodes = append(episodes, row.ToAPI())
	}
	return episodes
}

func EncodeAliases(aliases []string) (string, error) {
	if len(aliases) == 0 {
		return emptyJSONArray, nil
	}
	encoded, err := json.Marshal(aliases)
	return string(encoded), err
}
