package jellyfin

import (
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"net/http"
	"net/url"
	"strconv"
	"time"

	"magpie/internal/library"
	"magpie/internal/platform/settings"
)

const (
	pathUsers = "/Users"
	pathItems = "/Items"

	paramUserID         = "userId"
	paramRecursive      = "Recursive"
	paramItemTypes      = "IncludeItemTypes"
	paramFields         = "Fields"
	paramFilters        = "Filters"
	paramUserData       = "EnableUserData"
	paramImages         = "EnableImages"
	paramStartIndex     = "StartIndex"
	paramLimit          = "Limit"
	videoItemTypes      = "Movie,Episode"
	fieldPath           = "Path"
	paramSortBy         = "SortBy"
	paramSortOrder      = "SortOrder"
	filterPlayed        = "IsPlayed"
	sortDatePlayed      = "DatePlayed"
	sortDescending      = "Descending"
	queryTrue           = "true"
	queryFalse          = "false"
	playHistoryPageSize = 500
)

// playQuery is one listing of a user's videos.
type playQuery struct {
	params url.Values
	// untilUndated stops at the first video without a play date; the ones after it have none either.
	untilUndated bool
}

// playQueries together find every video a user finished or started. Jellyfin dates a play when it starts,
// but one stopped early is neither played nor resumable, so the newest plays come from sorting by that
// date. The played filter adds videos marked played without one.
var playQueries = []playQuery{
	{params: url.Values{paramFilters: {filterPlayed}}},
	{params: url.Values{paramSortBy: {sortDatePlayed}, paramSortOrder: {sortDescending}}, untilUndated: true},
}

type jellyfinUser struct {
	ID string `json:"Id"`
}

type userData struct {
	Played         bool       `json:"Played"`
	PlayCount      int        `json:"PlayCount"`
	LastPlayedDate *time.Time `json:"LastPlayedDate"`
}

type videoItem struct {
	ID       string   `json:"Id"`
	Path     string   `json:"Path"`
	UserData userData `json:"UserData"`
}

type itemsPage struct {
	Items            []videoItem `json:"Items"`
	TotalRecordCount int         `json:"TotalRecordCount"`
}

func (l *Library) PlayHistory(ctx context.Context) ([]library.PlayRecord, error) {
	conn, err := settings.Jellyfin.Get(ctx, l.store)
	if err != nil {
		return nil, err
	}
	var users []jellyfinUser
	if err := l.get(ctx, conn, pathUsers, nil, &users); err != nil {
		return nil, err
	}
	var records []library.PlayRecord
	for _, user := range users {
		items, err := l.playedItems(ctx, conn, user.ID)
		if err != nil {
			return nil, err
		}
		for _, item := range items {
			records = append(records, library.PlayRecord{
				Path: item.Path, User: user.ID, Played: item.UserData.Played,
				PlayCount: item.UserData.PlayCount, LastPlayedAt: item.UserData.LastPlayedDate,
			})
		}
	}
	return records, nil
}

// playedItems are the user's finished and started videos, each once.
func (l *Library) playedItems(ctx context.Context, conn settings.JellyfinConnection, user string) (map[string]videoItem, error) {
	items := map[string]videoItem{}
	for _, q := range playQueries {
		for start := 0; ; start += playHistoryPageSize {
			query := url.Values{
				paramUserID: {user}, paramRecursive: {queryTrue}, paramItemTypes: {videoItemTypes},
				paramFields: {fieldPath}, paramUserData: {queryTrue}, paramImages: {queryFalse},
				paramStartIndex: {strconv.Itoa(start)}, paramLimit: {strconv.Itoa(playHistoryPageSize)},
			}
			maps.Copy(query, q.params)
			var page itemsPage
			if err := l.get(ctx, conn, pathItems, query, &page); err != nil {
				return nil, err
			}
			more := q.collect(page.Items, items)
			if !more || len(page.Items) < playHistoryPageSize || start+len(page.Items) >= page.TotalRecordCount {
				break
			}
		}
	}
	return items, nil
}

// collect adds a page's videos to items, reporting false once the listing has nothing more to give.
func (q playQuery) collect(page []videoItem, items map[string]videoItem) bool {
	for _, item := range page {
		if q.untilUndated && item.UserData.LastPlayedDate == nil {
			return false
		}
		if item.Path != "" {
			items[item.ID] = item
		}
	}
	return true
}

func (l *Library) get(ctx context.Context, conn settings.JellyfinConnection, path string, query url.Values, into any) error {
	target, err := l.target(conn, path)
	if err != nil {
		return err
	}
	if len(query) > 0 {
		target += "?" + query.Encode()
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, target, nil)
	if err != nil {
		return err
	}
	req.Header.Set(authorizationHeader, fmt.Sprintf(tokenAuthorization, conn.APIKey))
	resp, err := l.client.Do(req)
	if err != nil {
		return fmt.Errorf("%w: %w", library.ErrJellyfinUnavailable, err)
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("%w: GET %s answered %s", library.ErrJellyfinUnavailable, path, resp.Status)
	}
	if err := json.NewDecoder(resp.Body).Decode(into); err != nil {
		return fmt.Errorf("%w: unreadable answer from GET %s: %w", library.ErrJellyfinUnavailable, path, err)
	}
	return nil
}
