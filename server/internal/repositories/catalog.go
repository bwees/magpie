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

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

const (
	ExternalIDSourceTMDB   = "TMDB"
	ExternalIDSourceImport = "IMPORT"

	orderByName  = "name COLLATE NOCASE, year, id"
	orderByAdded = "added_at DESC, id"
	orderByYear  = "year DESC, name COLLATE NOCASE, id"
	// orderByNextAiring puts the title with the soonest announced, unreleased episode first; titles
	// without one follow by name.
	orderByNextAiring = "(SELECT MIN(e.air_date) FROM catalog_episodes e WHERE e.title_id = catalog_titles.id " +
		"AND NOT e.released AND e.air_date IS NOT NULL) ASC NULLS LAST, " + orderByName
	orderEpisodes  = "season_number, episode_number"
	likeWildcard   = "%"
	likeEscape     = `\`
	emptyJSONArray = "[]"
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
	conn := r.db.Conn(ctx)
	if _, err := r.TitleRow(ctx, title); err != nil {
		return nil, err
	}
	rows, err := r.episodeRows(conn.Where("title_id = ?", title))
	if err != nil {
		return nil, err
	}
	return episodesToAPI(rows), nil
}

func (r *CatalogRepository) Episode(ctx context.Context, id domain.EpisodeID) (domain.Episode, error) {
	var row models.EpisodeRow
	if err := first(r.db.Conn(ctx).Where("id = ?", id), &row, domain.ErrEpisodeNotFound); err != nil {
		return domain.Episode{}, err
	}
	return row.ToAPI(), nil
}

func (r *CatalogRepository) EpisodeByNumber(ctx context.Context, title domain.TitleID, season, number int) (domain.Episode, error) {
	var row models.EpisodeRow
	query := r.db.Conn(ctx).Where("title_id = ? AND season_number = ? AND episode_number = ?", title, season, number)
	if err := first(query, &row, domain.ErrEpisodeNotFound); err != nil {
		return domain.Episode{}, err
	}
	return row.ToAPI(), nil
}

func (r *CatalogRepository) Wanted(ctx context.Context, title domain.TitleID) ([]domain.Episode, bool, error) {
	conn := r.db.Conn(ctx)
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
	rows, err := r.episodeRows(conn.Where("title_id = ? AND monitored AND released", title))
	if err != nil {
		return nil, false, err
	}
	return episodesToAPI(rows), len(rows) > 0, nil
}

func (r *CatalogRepository) WantedEpisodeIDs(ctx context.Context, scopes []domain.WantedScope) (map[domain.TitleID][]domain.EpisodeID, error) {
	wanted := map[domain.TitleID][]domain.EpisodeID{}
	if len(scopes) == 0 {
		return wanted, nil
	}
	ids := make([]domain.TitleID, 0, len(scopes))
	for _, scope := range scopes {
		ids = append(ids, scope.Title)
	}
	conn := r.db.Conn(ctx)
	var titles []models.TitleRow
	if err := conn.Where("id IN ?", ids).Find(&titles).Error; err != nil {
		return nil, err
	}
	var monitoredSeries []string
	for _, t := range titles {
		wanted[domain.TitleID(t.ID)] = []domain.EpisodeID{}
		if domain.MediaKind(t.Kind) == domain.MediaKindSeries && t.Monitored {
			monitoredSeries = append(monitoredSeries, t.ID)
		}
	}
	if len(monitoredSeries) == 0 {
		return wanted, nil
	}
	rows, err := r.episodeRows(conn.Where("title_id IN ? AND monitored AND released", monitoredSeries))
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
		wanted[title] = append(wanted[title], domain.EpisodeID(row.ID))
	}
	return wanted, nil
}

func (r *CatalogRepository) ImagePath(ctx context.Context, title domain.TitleID, kind string) (string, error) {
	var row models.ImageRow
	if err := first(r.db.Conn(ctx).Where("title_id = ? AND kind = ?", title, kind), &row, domain.ErrImageNotFound); err != nil {
		return "", err
	}
	return row.LocalPath, nil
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
	return r.GlobalLanguagesRow(ctx)
}

func (r *CatalogRepository) GlobalLanguages(ctx context.Context) ([]domain.WantedLanguage, error) {
	return r.GlobalLanguagesRow(ctx)
}

func (r *CatalogRepository) GlobalLanguagesRow(ctx context.Context) ([]domain.WantedLanguage, error) {
	var rows []models.LanguageRow
	if err := r.db.Conn(ctx).Order("position").Find(&rows).Error; err != nil {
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

// SeriesSummaries summarises the listed series. Titles without episodes are absent.
func (r *CatalogRepository) SeriesSummaries(ctx context.Context, titles []domain.TitleID) (map[domain.TitleID]SeriesSummary, error) {
	summaries := map[domain.TitleID]SeriesSummary{}
	if len(titles) == 0 {
		return summaries, nil
	}
	var counts []struct {
		TitleID domain.TitleID
		Seasons int
		Wanted  int
	}
	err := r.db.Conn(ctx).Model(&models.EpisodeRow{}).
		Select("title_id, COUNT(DISTINCT CASE WHEN season_number <> ? THEN season_number END) AS seasons, "+
			"SUM(CASE WHEN monitored AND released THEN 1 ELSE 0 END) AS wanted", domain.SpecialsSeason).
		Where("title_id IN ?", titles).Group("title_id").Scan(&counts).Error
	if err != nil {
		return nil, err
	}
	for _, c := range counts {
		summaries[c.TitleID] = SeriesSummary{Seasons: c.Seasons, WantedEpisodes: c.Wanted}
	}
	var upcoming []models.EpisodeRow
	err = r.db.Conn(ctx).Where("title_id IN ? AND NOT released AND air_date IS NOT NULL", titles).
		Order("title_id, air_date, " + orderEpisodes).Find(&upcoming).Error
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
	var row models.TitleRow
	err := first(r.db.Conn(ctx).Where("id = ?", id), &row, domain.ErrTitleNotFound)
	return row, err
}

func (r *CatalogRepository) TitleByTmdbRow(ctx context.Context, kind domain.MediaKind, id domain.TmdbID) (models.TitleRow, error) {
	var row models.TitleRow
	err := first(r.db.Conn(ctx).Where("kind = ? AND tmdb_id = ?", kind, id), &row, domain.ErrTitleNotFound)
	return row, err
}

func (r *CatalogRepository) TitleRows(ctx context.Context, q TitleQuery) ([]models.TitleRow, error) {
	query := r.db.Conn(ctx).Model(&models.TitleRow{})
	if q.Filter.Kind != nil {
		query = query.Where("kind = ?", *q.Filter.Kind)
	}
	if q.Filter.Monitored != nil {
		query = query.Where("monitored = ?", *q.Filter.Monitored)
	}
	if q.Filter.Released != nil {
		query = query.Where("released = ?", *q.Filter.Released)
	}
	if len(q.Filter.IDs) > 0 {
		query = query.Where("id IN ?", q.Filter.IDs)
	}
	if q.SeriesStatus != "" {
		query = query.Where("series_status = ?", q.SeriesStatus)
	}
	if search := strings.TrimSpace(q.Search); search != "" {
		pattern := likeWildcard + escapeLike(search) + likeWildcard
		query = query.Where(
			"name LIKE ? ESCAPE ? OR original_name LIKE ? ESCAPE ? OR aliases LIKE ? ESCAPE ?",
			pattern, likeEscape, pattern, likeEscape, pattern, likeEscape,
		)
	}
	order := orderByName
	switch q.Sort {
	case domain.TitleSortAdded:
		order = orderByAdded
	case domain.TitleSortYear:
		order = orderByYear
	case domain.TitleSortNextAiring:
		order = orderByNextAiring
	}
	var rows []models.TitleRow
	err := query.Order(order).Find(&rows).Error
	return rows, err
}

func (r *CatalogRepository) episodeRows(query *gorm.DB) ([]models.EpisodeRow, error) {
	var rows []models.EpisodeRow
	err := query.Order(orderEpisodes).Find(&rows).Error
	return rows, err
}

func (r *CatalogRepository) TitleEpisodes(ctx context.Context, title domain.TitleID) ([]models.EpisodeRow, error) {
	return r.episodeRows(r.db.Conn(ctx).Where("title_id = ?", title))
}

func (r *CatalogRepository) EpisodeRow(ctx context.Context, title domain.TitleID, id domain.EpisodeID) (models.EpisodeRow, error) {
	var row models.EpisodeRow
	err := first(r.db.Conn(ctx).Where("title_id = ? AND id = ?", title, id), &row, domain.ErrEpisodeNotFound)
	return row, err
}

// AiredUnreleased lists episodes with an air date that the release clock hasn't released yet.
func (r *CatalogRepository) AiredUnreleased(ctx context.Context) ([]models.EpisodeRow, error) {
	var rows []models.EpisodeRow
	err := r.db.Conn(ctx).Where("NOT released AND air_date IS NOT NULL").Order("title_id, " + orderEpisodes).Find(&rows).Error
	return rows, err
}

func (r *CatalogRepository) SaveEpisodes(ctx context.Context, rows []models.EpisodeRow) error {
	for _, row := range rows {
		if err := r.db.Conn(ctx).Save(&row).Error; err != nil {
			return err
		}
	}
	return nil
}

func (r *CatalogRepository) SeasonRows(ctx context.Context, title domain.TitleID) ([]models.SeasonRow, error) {
	var rows []models.SeasonRow
	err := r.db.Conn(ctx).Where("title_id = ?", title).Order("number").Find(&rows).Error
	return rows, err
}

func (r *CatalogRepository) Season(ctx context.Context, title domain.TitleID, number int) (models.SeasonRow, error) {
	var row models.SeasonRow
	err := first(r.db.Conn(ctx).Where("title_id = ? AND number = ?", title, number), &row, domain.ErrSeasonNotFound)
	return row, err
}

func (r *CatalogRepository) SaveSeason(ctx context.Context, row models.SeasonRow) error {
	return r.db.Conn(ctx).Save(&row).Error
}

// ReplaceSeasons swaps a Title's season rows for rows.
func (r *CatalogRepository) ReplaceSeasons(ctx context.Context, title domain.TitleID, rows []models.SeasonRow) error {
	if err := r.db.Conn(ctx).Where("title_id = ?", title).Delete(&models.SeasonRow{}).Error; err != nil {
		return err
	}
	if len(rows) == 0 {
		return nil
	}
	return r.db.Conn(ctx).Create(&rows).Error
}

// ReplaceGlobalLanguages stores langs as the global list, in order.
func (r *CatalogRepository) ReplaceGlobalLanguages(ctx context.Context, langs []domain.WantedLanguage) error {
	if err := r.db.Conn(ctx).Where("1 = 1").Delete(&models.LanguageRow{}).Error; err != nil {
		return err
	}
	rows := make([]models.LanguageRow, 0, len(langs))
	for position, lang := range langs {
		rows = append(rows, models.LanguageRow{Position: position, Language: string(lang.Language), Forced: lang.Forced, HearingImpaired: lang.HearingImpaired})
	}
	return r.db.Conn(ctx).Create(&rows).Error
}

func (r *CatalogRepository) ImageRows(ctx context.Context, title domain.TitleID) ([]models.ImageRow, error) {
	var rows []models.ImageRow
	err := r.db.Conn(ctx).Where("title_id = ?", title).Find(&rows).Error
	return rows, err
}

// Tracked finds which TMDB items are already Titles.
func (r *CatalogRepository) Tracked(ctx context.Context, kind domain.MediaKind, ids []domain.TmdbID) (map[domain.TmdbID]domain.TitleID, error) {
	found := map[domain.TmdbID]domain.TitleID{}
	if len(ids) == 0 {
		return found, nil
	}
	var rows []models.TitleRow
	if err := r.db.Conn(ctx).Select("id", "tmdb_id").Where("kind = ? AND tmdb_id IN ?", kind, ids).Find(&rows).Error; err != nil {
		return nil, err
	}
	for _, row := range rows {
		found[domain.TmdbID(row.TmdbID)] = domain.TitleID(row.ID)
	}
	return found, nil
}

func (r *CatalogRepository) CreateTitle(ctx context.Context, row models.TitleRow) error {
	return r.db.Conn(ctx).Create(&row).Error
}

func (r *CatalogRepository) TitlesOnProfile(ctx context.Context, profile domain.ProfileID) ([]domain.TitleID, error) {
	var ids []domain.TitleID
	err := r.db.Conn(ctx).Model(&models.TitleRow{}).Where("profile_id = ?", profile).Order("id").Pluck("id", &ids).Error
	return ids, err
}

func (r *CatalogRepository) SaveTitle(ctx context.Context, row models.TitleRow) error {
	return r.db.Conn(ctx).Save(&row).Error
}

func (r *CatalogRepository) DeleteTitle(ctx context.Context, id domain.TitleID) error {
	return r.db.Conn(ctx).Where("id = ?", id).Delete(&models.TitleRow{}).Error
}

func (r *CatalogRepository) SaveImage(ctx context.Context, row models.ImageRow) error {
	return r.db.Conn(ctx).Clauses(clause.OnConflict{UpdateAll: true}).Create(&row).Error
}

func (r *CatalogRepository) DeleteImage(ctx context.Context, title domain.TitleID, kind string) error {
	return r.db.Conn(ctx).Where("title_id = ? AND kind = ?", title, kind).Delete(&models.ImageRow{}).Error
}

// first reads one row, or returns missing.
func first(query *gorm.DB, dest any, missing error) error {
	err := query.Take(dest).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return missing
	}
	return err
}

func escapeLike(s string) string {
	replacer := strings.NewReplacer(likeEscape, likeEscape+likeEscape, likeWildcard, likeEscape+likeWildcard, "_", likeEscape+"_")
	return replacer.Replace(s)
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
