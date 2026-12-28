package jellyfin

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/url"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"magpie/internal/clients"
	"magpie/internal/domain"
	"magpie/internal/settings"
)

const (
	// ownerTagPrefix starts every tag Magpie owns, so it never touches the tags TMDB or the user add.
	ownerTagPrefix = "magpie-user-"

	pathUser       = "/Users/"
	policySuffix   = "/Policy"
	pathItem       = "/Items/"
	titleItemTypes = "Movie,Series"
	titleFields    = "ProviderIds,Tags,Path"
	providerTmdb   = "Tmdb"

	// seasonFolderPrefix starts the folder Library puts a series' episodes in, under the series' folder.
	seasonFolderPrefix = "Season "

	keyPolicy       = "Policy"
	keyAllowedTags  = "AllowedTags"
	keyTags         = "Tags"
	keyLockedFields = "LockedFields"
)

// itemTypes are the Jellyfin item types of a movie and a series.
var itemTypes = map[domain.MediaKind]string{domain.MediaKindMovie: "Movie", domain.MediaKindSeries: "Series"}

// Access decides which titles each Jellyfin user sees. It tags each movie and series with its owners, and
// limits a user who shows only their own titles to their tag.
type Access struct {
	store  *settings.Store
	client *http.Client
}

var (
	_ clients.JellyfinTags   = (*Access)(nil)
	_ clients.JellyfinFilter = (*Access)(nil)
	_ clients.JellyfinServer = (*Access)(nil)
)

func NewAccess(store *settings.Store) *Access {
	return &Access{store: store, client: &http.Client{Timeout: requestTimeout}}
}

// ownerTag is the tag of one Magpie user. Jellyfin compares tags without case.
func ownerTag(user domain.UserID) string {
	return ownerTagPrefix + strings.ToLower(string(user))
}

type titleItem struct {
	ID          string            `json:"Id"`
	Type        string            `json:"Type"`
	Path        string            `json:"Path"`
	Tags        []string          `json:"Tags"`
	ProviderIDs map[string]string `json:"ProviderIds"`
}

func (i titleItem) is(kind domain.MediaKind, tmdb domain.TmdbID) bool {
	return i.Type == itemTypes[kind] && i.ProviderIDs[providerTmdb] == strconv.FormatInt(int64(tmdb), 10)
}

type titleItems struct {
	Items []titleItem `json:"Items"`
}

func (a *Access) ServerID(ctx context.Context) (string, error) {
	info, err := read[systemInfo](ctx, a, pathSystemInfo)
	return info.ID, err
}

func (a *Access) User(ctx context.Context, id string) (clients.JellyfinUser, error) {
	entry, err := read[userEntry](ctx, a, pathUser+id)
	return entry.user(), err
}

func read[T any](ctx context.Context, a *Access, path string) (answer T, err error) {
	conn, err := settings.Jellyfin.Get(ctx, a.store)
	if err != nil {
		return answer, err
	}
	if err := a.call(ctx, conn, http.MethodGet, path, nil, nil, &answer); err != nil {
		return answer, fmt.Errorf("%w: %w", clients.ErrIdentityJellyfinUnavailable, err)
	}
	return answer, nil
}

func (a *Access) ShowOnlyOwnTitles(ctx context.Context, jellyfinUser string, user domain.UserID, on bool) error {
	conn, err := settings.Jellyfin.Get(ctx, a.store)
	if err != nil {
		return err
	}
	var account map[string]any
	if err := a.call(ctx, conn, http.MethodGet, pathUser+jellyfinUser, nil, nil, &account); err != nil {
		return fmt.Errorf("%w: %w", clients.ErrIdentityJellyfinUnavailable, err)
	}
	policy, _ := account[keyPolicy].(map[string]any)
	if policy == nil {
		return fmt.Errorf("%w: Jellyfin user %s has no policy", clients.ErrIdentityJellyfinUnavailable, jellyfinUser)
	}
	tag := ownerTag(user)
	allowed := slices.DeleteFunc(stringList(policy[keyAllowedTags]), func(t string) bool { return strings.EqualFold(t, tag) })
	if on {
		allowed = append(allowed, tag)
	}
	policy[keyAllowedTags] = allowed
	if err := a.call(ctx, conn, http.MethodPost, pathUser+jellyfinUser+policySuffix, nil, policy, nil); err != nil {
		return fmt.Errorf("%w: %w", clients.ErrIdentityJellyfinUnavailable, err)
	}
	return nil
}

func (a *Access) TagTitle(ctx context.Context, title clients.TitleTags) error {
	conn, items, err := a.titles(ctx)
	if err != nil {
		return err
	}
	tagger := a.tagger(ctx, conn)
	found, onPath := false, false
	for _, item := range items {
		if !item.is(title.Kind, title.Tmdb) {
			continue
		}
		found, onPath = true, onPath || slices.Contains(title.Paths, item.Path)
		if err := tagger.set(item, title.Owners, true); err != nil {
			return err
		}
	}
	if !found || (title.Kind == domain.MediaKindMovie && len(title.Paths) > 0 && !onPath) {
		tagger.writeNFOs(unscanned(title), title.Owners)
		return clients.ErrNotInJellyfin
	}
	return nil
}

// unscanned are the items Jellyfin makes for the title's files: a movie per file, and a series for the folder
// above a season folder. Jellyfin reads an NFO that is there before its first scan, so the item starts with
// the tags and no later write races its first metadata fetch.
func unscanned(title clients.TitleTags) []titleItem {
	var items []titleItem
	for _, path := range title.Paths {
		switch season := filepath.Dir(path); {
		case title.Kind == domain.MediaKindMovie:
			items = append(items, titleItem{Type: itemTypes[title.Kind], Path: path})
		case strings.HasPrefix(filepath.Base(season), seasonFolderPrefix):
			items = append(items, titleItem{Type: itemTypes[title.Kind], Path: filepath.Dir(season)})
		}
	}
	return items
}

func (a *Access) TagLibrary(ctx context.Context, titles []clients.TitleTags) error {
	conn, items, err := a.titles(ctx)
	if err != nil {
		return err
	}
	tagger := a.tagger(ctx, conn)
	for _, item := range items {
		var owners []domain.UserID
		for _, t := range titles {
			if item.is(t.Kind, t.Tmdb) {
				owners = t.Owners
				break
			}
		}
		if err := tagger.set(item, owners, false); err != nil {
			return err
		}
	}
	return nil
}

// titles lists every Jellyfin movie and series. Jellyfin has no working filter by TMDB ID.
func (a *Access) titles(ctx context.Context) (settings.JellyfinConnection, []titleItem, error) {
	conn, err := settings.Jellyfin.Get(ctx, a.store)
	if err != nil {
		return conn, nil, err
	}
	if conn.URL == "" || conn.APIKey == "" {
		return conn, nil, clients.ErrJellyfinOff
	}
	query := url.Values{
		paramRecursive: {queryTrue}, paramItemTypes: {titleItemTypes}, paramFields: {titleFields},
		paramUserData: {queryFalse}, paramImages: {queryFalse},
	}
	var page titleItems
	err = a.call(ctx, conn, http.MethodGet, pathItems, query, nil, &page)
	return conn, page.Items, err
}

// tagger writes owner tags. Jellyfin returns a whole item only for a user, so it finds an admin once.
type tagger struct {
	ctx   context.Context
	a     *Access
	conn  settings.JellyfinConnection
	admin string
}

func (a *Access) tagger(ctx context.Context, conn settings.JellyfinConnection) *tagger {
	return &tagger{ctx: ctx, a: a, conn: conn}
}

func ownerTags(owners []domain.UserID) []string {
	tags := make([]string, 0, len(owners))
	for _, owner := range owners {
		tags = append(tags, ownerTag(owner))
	}
	slices.Sort(tags)
	return tags
}

// set gives the item exactly the owners' tags and keeps its other tags. It locks the item's tags, so a
// metadata refresh keeps them, even one that replaces all metadata. Jellyfin lists items without their
// locks, so an item whose tags are right is read in full only when checkLock is set.
func (t *tagger) set(item titleItem, owners []domain.UserID, checkLock bool) error {
	want := ownerTags(owners)
	have := slices.Sorted(slices.Values(slices.DeleteFunc(slices.Clone(item.Tags), notOwnerTag)))
	tagged := slices.Equal(have, want)
	if tagged && !checkLock {
		return nil
	}
	admin, err := t.adminUser()
	if err != nil {
		return err
	}
	var full map[string]any
	if err := t.a.call(t.ctx, t.conn, http.MethodGet, pathItem+item.ID, url.Values{paramUserID: {admin}}, nil, &full); err != nil {
		return err
	}
	locked := stringList(full[keyLockedFields])
	if tagged && slices.Contains(locked, keyTags) {
		return nil
	}
	tags := slices.DeleteFunc(stringList(full[keyTags]), func(tag string) bool { return !notOwnerTag(tag) })
	full[keyTags] = append(tags, want...)
	if !slices.Contains(locked, keyTags) {
		full[keyLockedFields] = append(locked, keyTags)
	}
	return t.a.call(t.ctx, t.conn, http.MethodPost, pathItem+item.ID, nil, full, nil)
}

// writeNFOs puts the owners' tags in the NFO of each item. A failure only leaves the item to be tagged once
// Jellyfin has it.
func (t *tagger) writeNFOs(items []titleItem, owners []domain.UserID) {
	for _, item := range items {
		if err := writeNFOTags(nfoPath(item), nfoRoots[item.Type], ownerTags(owners)); err != nil {
			slog.WarnContext(t.ctx, "jellyfin: couldn't write the owner tags to the NFO", "item", item.Path, "error", err)
		}
	}
}

func notOwnerTag(tag string) bool {
	return !strings.HasPrefix(strings.ToLower(tag), ownerTagPrefix)
}

func (t *tagger) adminUser() (string, error) {
	if t.admin != "" {
		return t.admin, nil
	}
	var users []userEntry
	if err := t.a.call(t.ctx, t.conn, http.MethodGet, pathUsers, nil, nil, &users); err != nil {
		return "", err
	}
	for _, u := range users {
		if u.Policy.IsAdministrator {
			t.admin = u.ID
			return t.admin, nil
		}
	}
	return "", errors.New("jellyfin: no administrator account to read items with")
}

// stringList reads a JSON array of strings; anything else is empty.
func stringList(value any) []string {
	list, _ := value.([]any)
	out := make([]string, 0, len(list))
	for _, v := range list {
		if s, ok := v.(string); ok {
			out = append(out, s)
		}
	}
	return out
}

// call sends one request with the API key and decodes a JSON answer into into, when into is set.
func (a *Access) call(ctx context.Context, conn settings.JellyfinConnection, method, path string, query url.Values, body, into any) error {
	if conn.URL == "" || conn.APIKey == "" {
		return clients.ErrJellyfinOff
	}
	target, err := url.Parse(conn.URL)
	if err != nil {
		return fmt.Errorf("jellyfin: invalid URL: %w", err)
	}
	target = target.JoinPath(path)
	target.RawQuery = query.Encode()
	var payload bytes.Buffer
	if body != nil {
		if err := json.NewEncoder(&payload).Encode(body); err != nil {
			return err
		}
	}
	req, err := http.NewRequestWithContext(ctx, method, target.String(), &payload)
	if err != nil {
		return err
	}
	req.Header.Set(authorizationHeader, fmt.Sprintf(tokenAuthorization, conn.APIKey))
	req.Header.Set(contentTypeHeader, jsonContent)
	resp, err := a.client.Do(req)
	if err != nil {
		return fmt.Errorf("jellyfin: %s %s: %w", method, path, err)
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode < http.StatusOK || resp.StatusCode >= http.StatusMultipleChoices {
		return fmt.Errorf("jellyfin: %s %s answered %s", method, path, resp.Status)
	}
	if into == nil {
		return nil
	}
	if err := json.NewDecoder(resp.Body).Decode(into); err != nil {
		return fmt.Errorf("jellyfin: unreadable answer from %s %s: %w", method, path, err)
	}
	return nil
}
