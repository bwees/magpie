package fakes

import (
	"context"
	"slices"
	"strings"
	"sync"

	"magpie/internal/arrimport"
	"magpie/internal/domain"
	"magpie/internal/utils/scripted"
)

const (
	ArrStatus      scripted.Method = "Arr.Status"
	ArrRootFolders scripted.Method = "Arr.RootFolders"
	ArrLibrary     scripted.Method = "Arr.Library"

	ArrImportTMDBSeries        scripted.Method = "TMDB.Series"
	ArrImportTMDBSeason        scripted.Method = "TMDB.Season"
	ArrImportTMDBEpisodeGroups scripted.Method = "TMDB.EpisodeGroups"
	ArrImportTMDBEpisodeGroup  scripted.Method = "TMDB.EpisodeGroup"
	ArrImportTMDBFind          scripted.Method = "TMDB.Find"
	ArrImportTMDBSearch        scripted.Method = "TMDB.Search"
	ArrImportTMDBMovie         scripted.Method = "TMDB.Movie"
)

// Arr serves one library per app. An app without a library is unreachable.
type Arr struct {
	scripted.Script

	mu        sync.Mutex
	libraries map[arrimport.App]arrimport.ArrLibrary
}

var _ arrimport.Arr = (*Arr)(nil)

func NewArr() *Arr {
	return &Arr{libraries: map[arrimport.App]arrimport.ArrLibrary{}}
}

func (a *Arr) Put(lib arrimport.ArrLibrary) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.libraries[lib.App] = lib
}

func (a *Arr) library(app arrimport.App) (arrimport.ArrLibrary, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	lib, ok := a.libraries[app]
	if !ok {
		return arrimport.ArrLibrary{}, arrimport.ErrArrUnreachable
	}
	return lib, nil
}

func (a *Arr) Status(ctx context.Context, app arrimport.App, _ arrimport.Connection) (arrimport.ArrStatus, error) {
	if err := a.Enter(ctx, ArrStatus); err != nil {
		return arrimport.ArrStatus{}, err
	}
	lib, err := a.library(app)
	return arrimport.ArrStatus{AppName: string(app), Version: lib.Version}, err
}

func (a *Arr) RootFolders(ctx context.Context, app arrimport.App, _ arrimport.Connection) ([]arrimport.ArrRootFolder, error) {
	if err := a.Enter(ctx, ArrRootFolders); err != nil {
		return nil, err
	}
	lib, err := a.library(app)
	return lib.RootFolders, err
}

func (a *Arr) Library(ctx context.Context, app arrimport.App, _ arrimport.Connection, progress func(done, total int)) (arrimport.ArrLibrary, error) {
	if err := a.Enter(ctx, ArrLibrary); err != nil {
		return arrimport.ArrLibrary{}, err
	}
	lib, err := a.library(app)
	if err == nil && progress != nil {
		total := len(lib.Series) + len(lib.Movies)
		progress(total, total)
	}
	return lib, err
}

type arrImportFindKey struct {
	source, id string
}

// ArrImportTMDB serves what tests put in it; anything else is ErrTmdbNotFound.
type ArrImportTMDB struct {
	scripted.Script

	mu      sync.Mutex
	series  map[domain.TmdbID]arrimport.TmdbSeries
	seasons map[domain.TmdbID]map[int]arrimport.TmdbSeason
	groups  map[domain.TmdbID][]arrimport.TmdbGroup
	finds   map[arrImportFindKey]arrimport.TmdbFound
	movies  map[domain.TmdbID]arrimport.TmdbCandidate
	search  []arrimport.TmdbCandidate
}

var _ arrimport.TMDB = (*ArrImportTMDB)(nil)

func NewArrImportTMDB() *ArrImportTMDB {
	return &ArrImportTMDB{
		series: map[domain.TmdbID]arrimport.TmdbSeries{}, seasons: map[domain.TmdbID]map[int]arrimport.TmdbSeason{},
		groups: map[domain.TmdbID][]arrimport.TmdbGroup{}, finds: map[arrImportFindKey]arrimport.TmdbFound{}, movies: map[domain.TmdbID]arrimport.TmdbCandidate{},
	}
}

// PutSeries stores a series and its seasons; the series lists exactly those seasons.
func (t *ArrImportTMDB) PutSeries(series arrimport.TmdbSeries, seasons ...arrimport.TmdbSeason) {
	t.mu.Lock()
	defer t.mu.Unlock()
	series.Seasons = nil
	t.seasons[series.Tmdb] = map[int]arrimport.TmdbSeason{}
	for _, s := range seasons {
		series.Seasons = append(series.Seasons, s.Number)
		t.seasons[series.Tmdb][s.Number] = s
	}
	t.series[series.Tmdb] = series
}

func (t *ArrImportTMDB) PutGroup(series domain.TmdbID, g arrimport.TmdbGroup) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.groups[series] = append(t.groups[series], g)
}

func (t *ArrImportTMDB) PutFind(source, id string, found arrimport.TmdbFound) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.finds[arrImportFindKey{source: source, id: id}] = found
}

func (t *ArrImportTMDB) PutMovie(m arrimport.TmdbCandidate) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.movies[m.Tmdb] = m
}

// SetSearch makes every search return results whose names contain the query.
func (t *ArrImportTMDB) SetSearch(results ...arrimport.TmdbCandidate) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.search = results
}

func (t *ArrImportTMDB) Series(ctx context.Context, id domain.TmdbID) (arrimport.TmdbSeries, error) {
	if err := t.Enter(ctx, ArrImportTMDBSeries); err != nil {
		return arrimport.TmdbSeries{}, err
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	s, ok := t.series[id]
	if !ok {
		return arrimport.TmdbSeries{}, arrimport.ErrTmdbNotFound
	}
	return s, nil
}

func (t *ArrImportTMDB) Season(ctx context.Context, id domain.TmdbID, number int) (arrimport.TmdbSeason, error) {
	if err := t.Enter(ctx, ArrImportTMDBSeason); err != nil {
		return arrimport.TmdbSeason{}, err
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	s, ok := t.seasons[id][number]
	if !ok {
		return arrimport.TmdbSeason{}, arrimport.ErrTmdbNotFound
	}
	return s, nil
}

func (t *ArrImportTMDB) EpisodeGroups(ctx context.Context, id domain.TmdbID) ([]arrimport.TmdbGroupSummary, error) {
	if err := t.Enter(ctx, ArrImportTMDBEpisodeGroups); err != nil {
		return nil, err
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	var out []arrimport.TmdbGroupSummary
	for _, g := range t.groups[id] {
		out = append(out, arrimport.TmdbGroupSummary{ID: g.ID, Name: g.Name, Type: g.Type})
	}
	return out, nil
}

func (t *ArrImportTMDB) EpisodeGroup(ctx context.Context, groupID string) (arrimport.TmdbGroup, error) {
	if err := t.Enter(ctx, ArrImportTMDBEpisodeGroup); err != nil {
		return arrimport.TmdbGroup{}, err
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	for _, groups := range t.groups {
		if i := slices.IndexFunc(groups, func(g arrimport.TmdbGroup) bool { return g.ID == groupID }); i >= 0 {
			return groups[i], nil
		}
	}
	return arrimport.TmdbGroup{}, arrimport.ErrTmdbNotFound
}

func (t *ArrImportTMDB) Find(ctx context.Context, source, externalID string) (arrimport.TmdbFound, error) {
	if err := t.Enter(ctx, ArrImportTMDBFind); err != nil {
		return arrimport.TmdbFound{}, err
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.finds[arrImportFindKey{source: source, id: externalID}], nil
}

func (t *ArrImportTMDB) Search(ctx context.Context, query string) ([]arrimport.TmdbCandidate, error) {
	if err := t.Enter(ctx, ArrImportTMDBSearch); err != nil {
		return nil, err
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	var out []arrimport.TmdbCandidate
	for _, c := range t.search {
		if strings.Contains(strings.ToLower(c.Name), strings.ToLower(query)) {
			out = append(out, c)
		}
	}
	return out, nil
}

func (t *ArrImportTMDB) Movie(ctx context.Context, id domain.TmdbID) (arrimport.TmdbCandidate, error) {
	if err := t.Enter(ctx, ArrImportTMDBMovie); err != nil {
		return arrimport.TmdbCandidate{}, err
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	m, ok := t.movies[id]
	if !ok {
		return arrimport.TmdbCandidate{}, arrimport.ErrTmdbNotFound
	}
	return m, nil
}

// Disk knows which folders and files exist; every known folder is writable.
type Disk struct {
	mu      sync.Mutex
	folders map[string]bool
	files   map[string]bool
}

var _ arrimport.Disk = (*Disk)(nil)

func NewDisk() *Disk {
	return &Disk{folders: map[string]bool{}, files: map[string]bool{}}
}

func (d *Disk) AddFolder(path string) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.folders[path] = true
}

func (d *Disk) AddFile(path string) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.files[path] = true
}

func (d *Disk) CheckFolder(path string) arrimport.PathAccess {
	d.mu.Lock()
	defer d.mu.Unlock()
	switch {
	case !strings.HasPrefix(path, "/"):
		return arrimport.PathNotAbsolute
	case d.files[path]:
		return arrimport.PathNotFolder
	case d.folders[path]:
		return arrimport.PathOK
	}
	return arrimport.PathMissing
}

func (d *Disk) Exists(path string) bool {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.files[path] || d.folders[path]
}
