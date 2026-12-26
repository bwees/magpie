package controllers

import (
	"context"
	"net/http"
	"strings"
	"time"

	"magpie/internal/domain"
	"magpie/internal/dtos"
	"magpie/internal/providers"
	"magpie/internal/services"

	"github.com/bwees/gusset"
	"github.com/bwees/gusset/apperr"
	"github.com/bwees/gusset/web"
)

var errAdminOnly = apperr.Forbidden("only an admin can list the files of several titles")

// deleteTimeout is for many files on a slow disk, or many records of a root folder.
const deleteTimeout = 10 * time.Minute

type LibraryController struct {
	library *services.LibraryService
	gate    *providers.FileGate
}

func NewLibraryController(s *services.LibraryService, g *providers.FileGate) *LibraryController {
	return &LibraryController{library: s, gate: g}
}

func (c *LibraryController) RegisterRoutes(r *web.Router) {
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

func (c *LibraryController) files(ctx context.Context, in dtos.ListMediaFilesRequest) ([]dtos.MediaFileResponse, error) {
	files, err := c.listFiles(ctx, in)
	if err != nil {
		return nil, err
	}
	problems, err := c.library.RenameProblems(ctx, in.Title)
	if err != nil {
		return nil, err
	}
	out := make([]dtos.MediaFileResponse, 0, len(files))
	for _, f := range files {
		response := mediaFileResponse(f)
		response.RenameProblem = problems[f.ID]
		out = append(out, response)
	}
	return out, nil
}

func (c *LibraryController) listFiles(ctx context.Context, in dtos.ListMediaFilesRequest) ([]domain.MediaFile, error) {
	if in.Title != "" {
		if err := c.gate.Require(ctx, in.User, in.Title); err != nil {
			return nil, err
		}
		return c.library.FilesForTitle(ctx, in.Title)
	}
	if !in.User.Admin {
		return nil, errAdminOnly
	}
	return c.library.FilesForTitles(ctx, in.Titles, domain.FileFilter{Transcoded: in.Transcoded})
}

func (c *LibraryController) coverage(ctx context.Context, in dtos.CoverageRequest) ([]dtos.TitleCoverageResponse, error) {
	coverage, err := c.library.Coverage(ctx, in.Titles, in.Sort)
	out := make([]dtos.TitleCoverageResponse, 0, len(coverage))
	for _, cov := range coverage {
		out = append(out, dtos.TitleCoverageResponse(cov))
	}
	return out, err
}

func (c *LibraryController) file(ctx context.Context, in dtos.LibraryFileByID) (dtos.MediaFileResponse, error) {
	f, err := c.managedFile(ctx, in)
	return mediaFileResponse(f), err
}

func (c *LibraryController) managedFile(ctx context.Context, in dtos.LibraryFileByID) (domain.MediaFile, error) {
	f, err := c.library.File(ctx, in.ID)
	if err != nil {
		return domain.MediaFile{}, err
	}
	return f, c.gate.Require(ctx, in.User, f.Title)
}

func (c *LibraryController) rootFolders(ctx context.Context, _ gusset.None) ([]dtos.RootFolderResponse, error) {
	check, err := c.library.HardlinkCheck(ctx)
	return rootFolderResponses(check.Folders), err
}

func (c *LibraryController) addRootFolder(ctx context.Context, in dtos.AddRootFolderRequest) (dtos.RootFolderResponse, error) {
	folder, err := c.library.AddRootFolder(ctx, in.Kind, strings.TrimSpace(in.Path))
	return rootFolderResponse(folder), err
}

func (c *LibraryController) deleteFile(ctx context.Context, in dtos.LibraryFileByID) (gusset.None, error) {
	f, err := c.managedFile(ctx, in)
	if err != nil {
		return gusset.None{}, err
	}
	return gusset.None{}, c.library.DeleteFile(ctx, f.ID)
}

func (c *LibraryController) removeRootFolder(ctx context.Context, in dtos.RootFolderByID) (gusset.None, error) {
	return gusset.None{}, c.library.RemoveRootFolder(ctx, in.ID)
}

func (c *LibraryController) hardlinkCheck(ctx context.Context, _ gusset.None) (dtos.HardlinkCheckResponse, error) {
	check, err := c.library.HardlinkCheck(ctx)
	return dtos.HardlinkCheckResponse{DownloadPath: check.DownloadPath, RootFolders: rootFolderResponses(check.Folders), Problem: check.Problem}, err
}

func (c *LibraryController) imports(ctx context.Context, in dtos.ListImportsRequest) ([]dtos.ImportResponse, error) {
	views, err := c.library.Imports(ctx, in.Statuses)
	out := make([]dtos.ImportResponse, 0, len(views))
	for _, v := range views {
		out = append(out, importResponse(v))
	}
	return out, err
}

func (c *LibraryController) importManually(ctx context.Context, in dtos.ManualImportRequest) (dtos.ImportResponse, error) {
	mapping := make([]domain.FileMapping, 0, len(in.Files))
	for _, f := range in.Files {
		mapping = append(mapping, domain.FileMapping(f))
	}
	v, err := c.library.ImportManually(ctx, in.Download, mapping)
	return importResponse(v), err
}

func (c *LibraryController) retryImport(ctx context.Context, in dtos.ImportByDownload) (dtos.ImportResponse, error) {
	v, err := c.library.RetryImport(ctx, in.Download)
	return importResponse(v), err
}

func (c *LibraryController) removeImport(ctx context.Context, in dtos.ImportByDownload) (gusset.None, error) {
	return gusset.None{}, c.library.RemoveImport(ctx, in.Download)
}

func episodeRefs(list []domain.EpisodeRef) []dtos.EpisodeRefResponse {
	out := make([]dtos.EpisodeRefResponse, 0, len(list))
	for _, ref := range list {
		out = append(out, dtos.EpisodeRefResponse{Episode: ref.Episode, Season: ref.Season, Number: ref.Number})
	}
	return out
}

func mediaFileResponse(f domain.MediaFile) dtos.MediaFileResponse {
	streams := make([]dtos.StreamResponse, 0, len(f.MediaInfo.Streams))
	for _, st := range f.MediaInfo.Streams {
		streams = append(streams, dtos.StreamResponse{
			Index: st.Index, Kind: st.Kind, Codec: st.Codec, Language: st.Language, Forced: st.Forced,
			Default: st.Default, Image: st.Image, Channels: st.Channels, BitDepth: st.BitDepth, BitrateKbps: st.BitrateKbps,
		})
	}
	return dtos.MediaFileResponse{
		ID: f.ID, Title: f.Title, Episodes: episodeRefs(f.Episodes), RootFolder: f.RootFolder, Path: f.Path,
		Size: f.Size, Quality: f.Quality, ReleaseName: f.ReleaseName, Origin: f.Origin, Download: f.Download,
		Transcoded: f.Transcoded, ImportedAt: f.ImportedAt, Available: f.Available,
		MediaInfo: dtos.MediaInfoResponse{
			Container: f.MediaInfo.Container, DurationSeconds: int64(f.MediaInfo.Duration.Std() / time.Second),
			BitrateKbps: f.MediaInfo.BitrateKbps, Width: f.MediaInfo.Width, Height: f.MediaInfo.Height,
			HDR: f.MediaInfo.HDR, Streams: streams,
		},
	}
}

func rootFolderResponse(f services.FolderLink) dtos.RootFolderResponse {
	return dtos.RootFolderResponse{
		ID: f.ID, Kind: f.Kind, Path: f.Path, Link: f.Link, TitleCount: f.TitleCount, ReviewCount: f.ReviewCount,
	}
}

func rootFolderResponses(folders []services.FolderLink) []dtos.RootFolderResponse {
	out := make([]dtos.RootFolderResponse, 0, len(folders))
	for _, f := range folders {
		out = append(out, rootFolderResponse(f))
	}
	return out
}

func importResponse(v services.ImportView) dtos.ImportResponse {
	files := make([]dtos.ImportFileResponse, 0, len(v.Files))
	for _, f := range v.Files {
		files = append(files, dtos.ImportFileResponse{Path: f.Path, Size: f.Size, Kind: f.Kind, Sample: f.Sample, Episodes: episodeRefs(f.Episodes)})
	}
	episodes := make([]dtos.ImportEpisodeResponse, 0, len(v.Episodes))
	for _, e := range v.Episodes {
		episodes = append(episodes, dtos.ImportEpisodeResponse{ID: e.ID, Season: e.Season, Number: e.Number, Name: e.Name})
	}
	return dtos.ImportResponse{
		Download: v.Download, Title: v.Title, TitleName: v.TitleName, Kind: v.Kind, ReleaseName: v.ReleaseName,
		Status: v.Status, Reason: v.LastError, Attempts: v.Attempts, Files: files, UpdatedAt: v.UpdatedAt,
		Episodes: episodes,
	}
}
