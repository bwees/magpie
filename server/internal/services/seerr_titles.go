package services

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"path"
	"regexp"
	"strings"
	"time"

	"magpie/internal/domain"
	"magpie/internal/dtos"
)

const (
	seerrParamLanguage      = "language"
	seerrParamAppend        = "append_to_response"
	seerrParamVideoLanguage = "include_video_language"
	seerrFallbackLanguage   = "en"

	seerrMovieExtras  = "credits,external_ids,release_dates,videos"
	seerrSeriesExtras = "credits,external_ids,content_ratings,videos"

	seerrFieldMediaType = "mediaType"
	seerrFieldMediaInfo = "mediaInfo"
	seerrFieldResults   = "results"
)

// SeerrList is one of TMDB's lists of titles.
type SeerrList struct {
	path string
	// media is empty where TMDB says the type of each title.
	media dtos.SeerrMediaType
	// releasedFrom is the parameter that keeps only the titles released from today on.
	releasedFrom string
	// fields hold the titles in the answer.
	fields []string
}

var (
	seerrResults = []string{seerrFieldResults}

	SeerrSearch             = SeerrList{path: "/search/multi", fields: seerrResults}
	SeerrTrendingList       = SeerrList{path: "/trending/all/day", fields: seerrResults}
	SeerrPopularMovieList   = SeerrList{path: "/discover/movie", media: dtos.SeerrMovie, fields: seerrResults}
	SeerrUpcomingMovieList  = SeerrList{path: "/discover/movie", media: dtos.SeerrMovie, releasedFrom: "primary_release_date.gte", fields: seerrResults}
	SeerrPopularSeriesList  = SeerrList{path: "/discover/tv", media: dtos.SeerrTV, fields: seerrResults}
	SeerrUpcomingSeriesList = SeerrList{path: "/discover/tv", media: dtos.SeerrTV, releasedFrom: "first_air_date.gte", fields: seerrResults}
)

func SeerrSimilarTo(title SeerrTitle) SeerrList {
	return SeerrList{path: title.path() + "/recommendations", media: seerrMediaType(title.Kind), fields: seerrResults}
}

func SeerrCollection(id int64) SeerrList {
	return SeerrList{path: fmt.Sprintf("/collection/%d", id), media: dtos.SeerrMovie, fields: []string{"parts"}}
}

func SeerrCredits(person int64) SeerrList {
	return SeerrList{path: fmt.Sprintf("/person/%d/combined_credits", person), fields: []string{"cast", "crew"}}
}

func (t SeerrTitle) path() string { return fmt.Sprintf("/%s/%d", seerrMediaType(t.Kind), t.Tmdb) }

// List returns TMDB's list with how it stands with each title.
func (s *SeerrService) List(ctx context.Context, viewer SeerrViewer, list SeerrList, query url.Values) (map[string]any, error) {
	if list.releasedFrom != "" {
		query.Set(list.releasedFrom, s.clock.Now().Format(time.DateOnly))
	}
	answer, err := s.fromTMDB(ctx, list.path, query)
	if err != nil {
		return nil, err
	}
	for _, field := range list.fields {
		for _, card := range objects(answer[field]) {
			if err := s.addStanding(ctx, viewer, card, list.media); err != nil {
				return nil, err
			}
		}
	}
	return answer, nil
}

func (s *SeerrService) addStanding(ctx context.Context, viewer SeerrViewer, card map[string]any, fallback dtos.SeerrMediaType) error {
	if _, named := card[seerrFieldMediaType].(string); !named && fallback != "" {
		card[seerrFieldMediaType] = string(fallback)
	}
	media, _ := card[seerrFieldMediaType].(string)
	kind, isTitle := SeerrKind(dtos.SeerrMediaType(media))
	id, hasID := card["id"].(float64)
	if !isTitle || !hasID {
		return nil
	}
	ref := SeerrTitle{kind, domain.TmdbID(id)}
	held, err := s.holdings(ctx, viewer, ref)
	if err != nil {
		return err
	}
	if info := seerrMediaInfo(ref, held, viewer.requestsFor(ref, held.title), nil); info.Status != dtos.SeerrMediaUnknown || len(info.Requests) > 0 {
		card[seerrFieldMediaInfo] = info
	}
	return nil
}

func (s *SeerrService) Title(ctx context.Context, viewer SeerrViewer, ref SeerrTitle, language string) (map[string]any, error) {
	if language == "" {
		language = seerrFallbackLanguage
	}
	extras := seerrMovieExtras
	if ref.Kind == domain.MediaKindSeries {
		extras = seerrSeriesExtras
	}
	answer, err := s.fromTMDB(ctx, ref.path(), url.Values{
		seerrParamLanguage:      {language},
		seerrParamAppend:        {extras},
		seerrParamVideoLanguage: {language + "," + seerrFallbackLanguage},
	})
	if err != nil {
		return nil, err
	}
	videos, _ := answer["videos"].(map[string]any)
	answer["relatedVideos"] = videos[seerrFieldResults]
	answer["releases"] = answer["releaseDates"]
	answer["collection"] = answer["belongsToCollection"]

	seasons := []int{}
	for _, season := range objects(answer["seasons"]) {
		if number, ok := season["seasonNumber"].(float64); ok {
			seasons = append(seasons, int(number))
		}
	}
	held, err := s.holdings(ctx, viewer, ref)
	answer[seerrFieldMediaInfo] = seerrMediaInfo(ref, held, viewer.requestsFor(ref, held.title), seasons)
	return answer, err
}

func (s *SeerrService) Person(ctx context.Context, id int64, query url.Values) (map[string]any, error) {
	return s.fromTMDB(ctx, fmt.Sprintf("/person/%d", id), query)
}

// Backdrops returns the file names of today's trending backdrops.
func (s *SeerrService) Backdrops(ctx context.Context) ([]string, error) {
	answer, err := s.fromTMDB(ctx, SeerrTrendingList.path, url.Values{})
	files := []string{}
	for _, card := range objects(answer[seerrFieldResults]) {
		if file, ok := card["backdropPath"].(string); ok {
			files = append(files, path.Base(file))
		}
	}
	return files, err
}

// fromTMDB returns TMDB's answer with the field names that Seerr gives it.
func (s *SeerrService) fromTMDB(ctx context.Context, path string, query url.Values) (map[string]any, error) {
	raw, err := s.tmdb.Answer(ctx, path, query)
	if err != nil {
		return nil, err
	}
	var answer map[string]any
	if err := json.Unmarshal(raw, &answer); err != nil {
		return nil, fmt.Errorf("tmdb %s: decoding: %w", path, err)
	}
	return camelCased(answer).(map[string]any), nil
}

// keptAsIs are the fields whose contents Seerr passes on with TMDB's own names.
var keptAsIs = map[string]bool{"release_dates": true, "content_ratings": true, "created_by": true}

var afterUnderscore = regexp.MustCompile(`_[a-z]`)

func camelCased(value any) any {
	switch value := value.(type) {
	case []any:
		for i := range value {
			value[i] = camelCased(value[i])
		}
	case map[string]any:
		renamed := make(map[string]any, len(value))
		for name, field := range value {
			if !keptAsIs[name] {
				field = camelCased(field)
			}
			renamed[afterUnderscore.ReplaceAllStringFunc(name, func(match string) string { return strings.ToUpper(match[1:]) })] = field
		}
		return renamed
	}
	return value
}

func objects(value any) []map[string]any {
	entries, _ := value.([]any)
	found := make([]map[string]any, 0, len(entries))
	for _, entry := range entries {
		if object, ok := entry.(map[string]any); ok {
			found = append(found, object)
		}
	}
	return found
}
