package library

import (
	"context"
	"net/http"
	"strings"
	"time"

	"magpie/internal/domain"
	"magpie/internal/library/api"
	"magpie/internal/platform/access"

	"github.com/bwees/gusset"
	"github.com/bwees/gusset/apperr"
	"github.com/bwees/gusset/web"
)

// ErrTitleRequired rejects a list of files for no title, or for one title and several titles at once.
var ErrTitleRequired = apperr.New(apperr.KindInvalid, "title_required", "pass either one title or a list of titles")

var errAdminOnly = apperr.Forbidden("only an admin can list the files of several titles")

// deleteTimeout is for many files on a slow disk, or many records of a root folder.
const deleteTimeout = 10 * time.Minute

type ListMediaFilesRequest struct {
	Title  domain.TitleID   `query:"title" doc:"One title's files"`
	Titles []domain.TitleID `query:"titles" maxItems:"500" doc:"Several titles' files, at most 500 titles"`
	// Transcoded only narrows the files of several titles.
	Transcoded *bool `query:"transcoded" doc:"With titles: only transcoded (true) or not transcoded (false) files"`
	User       domain.Principal
}

func (in ListMediaFilesRequest) Validate() error {
	if (in.Title == "") == (len(in.Titles) == 0) {
		return ErrTitleRequired
	}
	return nil
}

type CoverageRequest struct {
	Titles []domain.TitleID `query:"titles" maxItems:"500" doc:"Title IDs, at most 500"`
	Sort   CoverageSort     `query:"sort" doc:"MISSING puts the most missing wanted episodes first; left out keeps the input order"`
}

type LibraryFileByID struct {
	ID   domain.MediaFileID `path:"id"`
	User domain.Principal
}

type RootFolderByID struct {
	ID string `path:"id"`
}

type ListImportsRequest struct {
	Statuses []ImportStatus `query:"status" required:"true" doc:"Only these statuses"`
}

type ImportByDownload struct {
	Download domain.DownloadID `path:"downloadId"`
}

type StreamResponse struct {
	Index       int             `json:"index"`
	Kind        api.StreamKind  `json:"kind"`
	Codec       string          `json:"codec"`
	Language    domain.Language `json:"language"`
	Forced      bool            `json:"forced"`
	Default     bool            `json:"default"`
	Image       bool            `json:"image"`
	Channels    int             `json:"channels"`
	BitDepth    int             `json:"bitDepth"`
	BitrateKbps int             `json:"bitrateKbps"`
}

type MediaInfoResponse struct {
	Container       string           `json:"container"`
	DurationSeconds int64            `json:"durationSeconds"`
	BitrateKbps     int              `json:"bitrateKbps"`
	Width           int              `json:"width"`
	Height          int              `json:"height"`
	HDR             api.HDRFormat    `json:"hdr"`
	Streams         []StreamResponse `json:"streams"`
}

type EpisodeRefResponse struct {
	Episode domain.EpisodeID `json:"episode"`
	Season  int              `json:"season"`
	Number  int              `json:"number"`
}

// MediaFileResponse is one file of the title page's Files tab.
type MediaFileResponse struct {
	ID          domain.MediaFileID   `json:"id"`
	Title       domain.TitleID       `json:"title"`
	Episodes    []EpisodeRefResponse `json:"episodes"`
	RootFolder  string               `json:"rootFolder"`
	Path        string               `json:"path"`
	Size        int64                `json:"size"`
	Quality     domain.Quality       `json:"quality"`
	ReleaseName string               `json:"releaseName"`
	MediaInfo   MediaInfoResponse    `json:"mediaInfo"`
	Origin      domain.Origin        `json:"origin"`
	Download    *domain.DownloadID   `json:"download,omitzero"`
	Transcoded  bool                 `json:"transcoded"`
	ImportedAt  time.Time            `json:"importedAt"`
	Available   bool                 `json:"available"`
	// RenameProblem says why the file kept its old name after an episode-group change.
	RenameProblem string `json:"renameProblem,omitzero"`
}

// TitleCoverageResponse is one series row's coverage on the TV page.
type TitleCoverageResponse struct {
	Title             domain.TitleID `json:"title"`
	EpisodesWanted    int            `json:"episodesWanted"`
	EpisodesWithFile  int            `json:"episodesWithFile"`
	EpisodesAvailable int            `json:"episodesAvailable"`
	SizeBytes         int64          `json:"sizeBytes"`
}

// RootFolderResponse is a root folder with its hardlink check result.
type RootFolderResponse struct {
	ID   string           `json:"id"`
	Kind domain.MediaKind `json:"kind"`
	Path string           `json:"path"`
	// Link is HARDLINK (same filesystem as the downloads), COPY or UNKNOWN.
	Link LinkMode `json:"link"`
	// TitleCount is how many titles have tracked files in the folder. Removal stops tracking these files.
	TitleCount int `json:"titleCount"`
	// ReviewCount is how many of its folders wait in scan review. Removal deletes these records.
	ReviewCount int `json:"reviewCount"`
}

type AddRootFolderRequest struct {
	Kind domain.MediaKind `json:"kind"`
	Path string           `json:"path"`
}

type HardlinkCheckResponse struct {
	// DownloadPath is qBittorrent's download folder as Magpie sees it; "" when unknown.
	DownloadPath string               `json:"downloadPath"`
	RootFolders  []RootFolderResponse `json:"rootFolders"`
	// Problem says why the result is UNKNOWN.
	Problem string `json:"problem,omitzero"`
}

type ImportFileResponse struct {
	Path     string               `json:"path"`
	Size     int64                `json:"size"`
	Kind     FileKind             `json:"kind"`
	Sample   bool                 `json:"sample"`
	Episodes []EpisodeRefResponse `json:"episodes"`
}

type ImportEpisodeResponse struct {
	ID     domain.EpisodeID `json:"id"`
	Season int              `json:"season"`
	Number int              `json:"number"`
	Name   string           `json:"name"`
}

// ImportResponse is one row of Activity → Imports.
type ImportResponse struct {
	Download    domain.DownloadID `json:"download"`
	Title       domain.TitleID    `json:"title"`
	TitleName   string            `json:"titleName"`
	Kind        domain.MediaKind  `json:"kind"`
	ReleaseName string            `json:"releaseName"`
	// Status is PENDING, IMPORTED, FAILED, MANUAL or REMOVED.
	Status    ImportStatus         `json:"status"`
	Reason    string               `json:"reason"`
	Attempts  int                  `json:"attempts"`
	Files     []ImportFileResponse `json:"files"`
	UpdatedAt time.Time            `json:"updatedAt"`
	// Episodes are the series' episodes for the mapping picker; empty for a movie.
	Episodes []ImportEpisodeResponse `json:"episodes"`
}

type FileMappingRequest struct {
	Path string `json:"path"`
	// Episodes are the episodes the video holds; empty for a movie.
	Episodes []domain.EpisodeID `json:"episodes"`
}

// ManualImportRequest imports the listed videos as the given episodes; videos left out are skipped.
type ManualImportRequest struct {
	ImportByDownload
	Files []FileMappingRequest `json:"files"`
}

type Controller struct {
	library *Service
	gate    *access.FileGate
}

func NewController(s *Service, g *access.FileGate) *Controller {
	return &Controller{library: s, gate: g}
}

func (c *Controller) RegisterRoutes(r *web.Router) {
	admin, manager := web.Needs(domain.PermissionAdmin), web.Needs(domain.PermissionManageFiles)
	r.Get("/library/files", c.files, web.Route{Access: manager, ID: "listMediaFiles", Summary: "One title's media files (file managers), or several titles' files in input order (admin); newest first per title"})
	r.Get("/library/coverage", c.coverage, web.Route{Access: admin, ID: "getCoverage", Summary: "Wanted episodes, those with a file and those available, and size per title, in input order or sorted (admin)"})
	r.Get("/library/files/{id}", c.file, web.Route{Access: manager, ID: "getMediaFile", Summary: "One media file with its media info (file managers)"})
	r.Delete("/library/files/{id}", c.deleteFile, web.Route{Access: manager, Timeout: deleteTimeout, ID: "deleteMediaFile", Summary: "Delete a media file from disk; other contexts drop what they keep for it (file managers)"})
	r.Get("/library/root-folders", c.rootFolders, web.Route{Access: admin, ID: "listRootFolders", Summary: "Root folders with their hardlink check (admin)"})
	r.Post("/library/root-folders", c.addRootFolder, web.Route{Access: admin, ID: "addRootFolder", Summary: "Add a root folder; it must exist and be writable (admin)"})
	r.Delete("/library/root-folders/{id}", c.removeRootFolder, web.Route{Access: admin, Timeout: deleteTimeout, ID: "removeRootFolder", Summary: "Forget a root folder and stop tracking its media files; the files stay on disk (admin)"})
	r.Get("/library/hardlink-check", c.hardlinkCheck, web.Route{Access: admin, ID: "getHardlinkCheck", Summary: "Whether qBittorrent's download folder shares a filesystem with each root folder (admin)"})
	r.Get("/library/imports", c.imports, web.Route{Access: admin, ID: "listImports", Summary: "Imports in the given statuses, most recently changed first (admin)"})
	r.Post("/library/imports/{downloadId}/manual", c.importManually, web.Route{Access: admin, Status: http.StatusAccepted, ID: "importManually", Summary: "Import a failed or manual import with a file → episodes mapping (admin)"})
	r.Post("/library/imports/{downloadId}/retry", c.retryImport, web.Route{Access: admin, Status: http.StatusAccepted, ID: "retryImport", Summary: "Run a failed or manual import again (admin)"})
	r.Delete("/library/imports/{downloadId}", c.removeImport, web.Route{Access: admin, ID: "removeImport", Summary: "Remove & blocklist a failed or manual import; Acquisition drops its download and grabs another (admin)"})
}

func (c *Controller) files(ctx context.Context, in ListMediaFilesRequest) ([]MediaFileResponse, error) {
	files, err := c.listFiles(ctx, in)
	if err != nil {
		return nil, err
	}
	problems, err := c.library.RenameProblems(ctx, in.Title)
	if err != nil {
		return nil, err
	}
	out := make([]MediaFileResponse, 0, len(files))
	for _, f := range files {
		response := mediaFileResponse(f)
		response.RenameProblem = problems[f.ID]
		out = append(out, response)
	}
	return out, nil
}

func (c *Controller) listFiles(ctx context.Context, in ListMediaFilesRequest) ([]api.MediaFile, error) {
	if in.Title != "" {
		if err := c.gate.Require(ctx, in.User, in.Title); err != nil {
			return nil, err
		}
		return c.library.FilesForTitle(ctx, in.Title)
	}
	if !in.User.Admin {
		return nil, errAdminOnly
	}
	return c.library.FilesForTitles(ctx, in.Titles, api.FileFilter{Transcoded: in.Transcoded})
}

func (c *Controller) coverage(ctx context.Context, in CoverageRequest) ([]TitleCoverageResponse, error) {
	coverage, err := c.library.Coverage(ctx, in.Titles, in.Sort)
	out := make([]TitleCoverageResponse, 0, len(coverage))
	for _, cov := range coverage {
		out = append(out, TitleCoverageResponse(cov))
	}
	return out, err
}

func (c *Controller) file(ctx context.Context, in LibraryFileByID) (MediaFileResponse, error) {
	f, err := c.managedFile(ctx, in)
	return mediaFileResponse(f), err
}

func (c *Controller) managedFile(ctx context.Context, in LibraryFileByID) (api.MediaFile, error) {
	f, err := c.library.File(ctx, in.ID)
	if err != nil {
		return api.MediaFile{}, err
	}
	return f, c.gate.Require(ctx, in.User, f.Title)
}

func (c *Controller) rootFolders(ctx context.Context, _ gusset.None) ([]RootFolderResponse, error) {
	check, err := c.library.HardlinkCheck(ctx)
	return rootFolderResponses(check.Folders), err
}

func (c *Controller) addRootFolder(ctx context.Context, in AddRootFolderRequest) (RootFolderResponse, error) {
	folder, err := c.library.AddRootFolder(ctx, in.Kind, strings.TrimSpace(in.Path))
	return rootFolderResponse(folder), err
}

func (c *Controller) deleteFile(ctx context.Context, in LibraryFileByID) (gusset.None, error) {
	f, err := c.managedFile(ctx, in)
	if err != nil {
		return gusset.None{}, err
	}
	return gusset.None{}, c.library.DeleteFile(ctx, f.ID)
}

func (c *Controller) removeRootFolder(ctx context.Context, in RootFolderByID) (gusset.None, error) {
	return gusset.None{}, c.library.RemoveRootFolder(ctx, in.ID)
}

func (c *Controller) hardlinkCheck(ctx context.Context, _ gusset.None) (HardlinkCheckResponse, error) {
	check, err := c.library.HardlinkCheck(ctx)
	return HardlinkCheckResponse{DownloadPath: check.DownloadPath, RootFolders: rootFolderResponses(check.Folders), Problem: check.Problem}, err
}

func (c *Controller) imports(ctx context.Context, in ListImportsRequest) ([]ImportResponse, error) {
	views, err := c.library.Imports(ctx, in.Statuses)
	out := make([]ImportResponse, 0, len(views))
	for _, v := range views {
		out = append(out, importResponse(v))
	}
	return out, err
}

func (c *Controller) importManually(ctx context.Context, in ManualImportRequest) (ImportResponse, error) {
	mapping := make([]FileMapping, 0, len(in.Files))
	for _, f := range in.Files {
		mapping = append(mapping, FileMapping(f))
	}
	v, err := c.library.ImportManually(ctx, in.Download, mapping)
	return importResponse(v), err
}

func (c *Controller) retryImport(ctx context.Context, in ImportByDownload) (ImportResponse, error) {
	v, err := c.library.RetryImport(ctx, in.Download)
	return importResponse(v), err
}

func (c *Controller) removeImport(ctx context.Context, in ImportByDownload) (gusset.None, error) {
	return gusset.None{}, c.library.RemoveImport(ctx, in.Download)
}

func episodeRefs(list []domain.EpisodeRef) []EpisodeRefResponse {
	out := make([]EpisodeRefResponse, 0, len(list))
	for _, ref := range list {
		out = append(out, EpisodeRefResponse{Episode: ref.Episode, Season: ref.Season, Number: ref.Number})
	}
	return out
}

func mediaFileResponse(f api.MediaFile) MediaFileResponse {
	streams := make([]StreamResponse, 0, len(f.MediaInfo.Streams))
	for _, st := range f.MediaInfo.Streams {
		streams = append(streams, StreamResponse{
			Index: st.Index, Kind: st.Kind, Codec: st.Codec, Language: st.Language, Forced: st.Forced,
			Default: st.Default, Image: st.Image, Channels: st.Channels, BitDepth: st.BitDepth, BitrateKbps: st.BitrateKbps,
		})
	}
	return MediaFileResponse{
		ID: f.ID, Title: f.Title, Episodes: episodeRefs(f.Episodes), RootFolder: f.RootFolder, Path: f.Path,
		Size: f.Size, Quality: f.Quality, ReleaseName: f.ReleaseName, Origin: f.Origin, Download: f.Download,
		Transcoded: f.Transcoded, ImportedAt: f.ImportedAt, Available: f.Available,
		MediaInfo: MediaInfoResponse{
			Container: f.MediaInfo.Container, DurationSeconds: int64(f.MediaInfo.Duration.Std() / time.Second),
			BitrateKbps: f.MediaInfo.BitrateKbps, Width: f.MediaInfo.Width, Height: f.MediaInfo.Height,
			HDR: f.MediaInfo.HDR, Streams: streams,
		},
	}
}

func rootFolderResponse(f FolderLink) RootFolderResponse {
	return RootFolderResponse{
		ID: f.ID, Kind: f.Kind, Path: f.Path, Link: f.Link, TitleCount: f.TitleCount, ReviewCount: f.ReviewCount,
	}
}

func rootFolderResponses(folders []FolderLink) []RootFolderResponse {
	out := make([]RootFolderResponse, 0, len(folders))
	for _, f := range folders {
		out = append(out, rootFolderResponse(f))
	}
	return out
}

func importResponse(v ImportView) ImportResponse {
	files := make([]ImportFileResponse, 0, len(v.Files))
	for _, f := range v.Files {
		files = append(files, ImportFileResponse{Path: f.Path, Size: f.Size, Kind: f.Kind, Sample: f.Sample, Episodes: episodeRefs(f.Episodes)})
	}
	episodes := make([]ImportEpisodeResponse, 0, len(v.Episodes))
	for _, e := range v.Episodes {
		episodes = append(episodes, ImportEpisodeResponse{ID: e.ID, Season: e.Season, Number: e.Number, Name: e.Name})
	}
	return ImportResponse{
		Download: v.Download, Title: v.Title, TitleName: v.TitleName, Kind: v.Kind, ReleaseName: v.ReleaseName,
		Status: v.Status, Reason: v.LastError, Attempts: v.Attempts, Files: files, UpdatedAt: v.UpdatedAt,
		Episodes: episodes,
	}
}
