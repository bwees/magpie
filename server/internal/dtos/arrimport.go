package dtos

import (
	"magpie/internal/arrimport"
	"magpie/internal/domain"
)

type MigrationSource struct {
	App         arrimport.App `json:"app"`
	URL         string        `json:"url"`
	Version     string        `json:"version"`
	Skipped     bool          `json:"skipped"`
	RootFolders []string      `json:"rootFolders"`
}

type MigrationPath struct {
	App    arrimport.App        `json:"app"`
	From   string               `json:"from"`
	To     string               `json:"to"`
	Access arrimport.PathAccess `json:"access"`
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
	App     arrimport.App `json:"app"`
	Matched int           `json:"matched"`
	Review  int           `json:"review"`
	Skipped int           `json:"skipped"`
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
	ID         string                  `json:"id"`
	App        arrimport.App           `json:"app"`
	Kind       domain.MediaKind        `json:"kind"`
	Name       string                  `json:"name"`
	Year       int                     `json:"year"`
	Candidates []MigrationCandidate    `json:"candidates"`
	Decision   arrimport.TitleDecision `json:"decision"`
	Tmdb       []domain.TmdbID         `json:"tmdb"`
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
	ID            string                      `json:"id"`
	Name          string                      `json:"name"`
	SonarrSeasons []MigrationSeasonCount      `json:"sonarrSeasons"`
	TmdbSeasons   []MigrationSeasonCount      `json:"tmdbSeasons"`
	Groups        []MigrationGroupOption      `json:"groups"`
	Suggested     string                      `json:"suggested"`
	Decision      arrimport.NumberingDecision `json:"decision"`
	Group         string                      `json:"group"`
}

type MigrationClash struct {
	ID     string                `json:"id"`
	Kind   arrimport.ClashKind   `json:"kind"`
	Name   string                `json:"name"`
	Sonarr []string              `json:"sonarr"`
	Radarr []string              `json:"radarr"`
	Choice arrimport.ClashChoice `json:"choice"`
}

type MigrationSpecReview struct {
	ID         string                 `json:"id"`
	FormatName string                 `json:"formatName"`
	App        arrimport.App          `json:"app"`
	SpecName   string                 `json:"specName"`
	Kind       string                 `json:"kind"`
	RawValue   string                 `json:"rawValue"`
	Reason     string                 `json:"reason"`
	Options    []string               `json:"options"`
	Decision   arrimport.SpecDecision `json:"decision"`
	Value      string                 `json:"value"`
}

type MigrationSeriesTypeReview struct {
	ID       string                       `json:"id"`
	Name     string                       `json:"name"`
	Type     string                       `json:"type"`
	Decision arrimport.SeriesTypeDecision `json:"decision"`
}

type MigrationQueueCount struct {
	Queue   arrimport.ReviewQueue `json:"queue"`
	Total   int                   `json:"total"`
	Pending int                   `json:"pending"`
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
	Step     arrimport.CommitStep `json:"step"`
	Imported int                  `json:"imported"`
}

type MigrationSummary struct {
	Steps         []MigrationSummaryStep `json:"steps"`
	SkippedTitles []string               `json:"skippedTitles"`
	MissingFiles  []string               `json:"missingFiles"`
	UnmappedFiles []string               `json:"unmappedFiles"`
}

// MigrationResponse is the whole Sonarr/Radarr import as the wizard shows it. API keys are never sent back.
type MigrationResponse struct {
	Phase            arrimport.Phase   `json:"phase"`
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
	App    arrimport.App `json:"app"`
	URL    string        `json:"url,omitzero"`
	APIKey string        `json:"apiKey,omitzero"`
	// Skip leaves the app out of the import.
	Skip bool `json:"skip,omitzero"`
}

type MigrationPathRequest struct {
	App  arrimport.App `json:"app"`
	From string        `json:"from"`
	To   string        `json:"to,omitzero"`
}

type MigrationPathsRequest struct {
	Paths []MigrationPathRequest `json:"paths"`
}

type MigrationPathCheckRequest struct {
	Path string `json:"path,omitzero"`
}

type MigrationPathCheck struct {
	Path   string               `json:"path"`
	Access arrimport.PathAccess `json:"access"`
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
	Queue      arrimport.ReviewQueue        `json:"queue"`
	ID         string                       `json:"id"`
	Title      arrimport.TitleDecision      `json:"title,omitzero"`
	Tmdb       []domain.TmdbID              `json:"tmdb,omitzero"`
	Numbering  arrimport.NumberingDecision  `json:"numbering,omitzero"`
	Group      string                       `json:"group,omitzero"`
	Clash      arrimport.ClashChoice        `json:"clash,omitzero"`
	Spec       arrimport.SpecDecision       `json:"spec,omitzero"`
	Value      string                       `json:"value,omitzero"`
	SeriesType arrimport.SeriesTypeDecision `json:"seriesType,omitzero"`
}

type MigrationSkipQueueRequest struct {
	Queue arrimport.ReviewQueue `json:"queue"`
}

type MigrationSearchRequest struct {
	Kind  domain.MediaKind `query:"kind" required:"true"`
	Query string           `query:"q" required:"true" doc:"Search text"`
}
