package services

import (
	"fmt"
	"slices"

	"magpie/internal/domain"
	"magpie/internal/owner"
	"magpie/internal/settings"

	"github.com/bwees/gusset/apperr"
)

var ErrInvalidDownloadOptions = apperr.New(apperr.KindInvalid, "invalid_download_options", "the download options are not valid")

// DownloadOptions are Settings → Downloads: the blocked-file check and the download timeouts.
type DownloadOptions struct {
	BlockedFilesEnabled bool              `json:"blockedFilesEnabled"`
	BlockedPatterns     []string          `json:"blockedPatterns"`
	MetadataTimeout     settings.Duration `json:"metadataTimeout"`
	StalledLimit        settings.Duration `json:"stalledLimit"`
}

var DownloadOptionsKey = settings.NewKey(owner.Acquisition, "downloads", DownloadOptions{
	BlockedFilesEnabled: true,
	BlockedPatterns:     slices.Clone(DefaultBlockedPatterns),
	MetadataTimeout:     settings.Duration(domain.DefaultMetadataTimeout),
	StalledLimit:        settings.Duration(domain.DefaultStalledLimit),
})

// SeedingModeKey is the global "after download" mode; an indexer's override wins over it.
var SeedingModeKey = settings.NewKey(owner.Acquisition, "seedingMode", domain.SeedUntilGoals)

func (o DownloadOptions) Validate() error {
	var errs []error
	if _, err := compileBlockedPatterns(o.BlockedPatterns); err != nil {
		errs = append(errs, err)
	}
	if !within(o.MetadataTimeout.Std(), domain.MinMetadataTimeout, domain.MaxMetadataTimeout) {
		errs = append(errs, fmt.Errorf("metadata timeout must be %s-%s", domain.MinMetadataTimeout, domain.MaxMetadataTimeout))
	}
	if !within(o.StalledLimit.Std(), domain.MinStalledLimit, domain.MaxStalledLimit) {
		errs = append(errs, fmt.Errorf("stalled limit must be %s-%s", domain.MinStalledLimit, domain.MaxStalledLimit))
	}
	return domain.Invalid(ErrInvalidDownloadOptions, errs)
}

// blockedFiles is the check to run, or none when the user turned it off.
func (o DownloadOptions) blockedFiles() (blockedFiles, error) {
	if !o.BlockedFilesEnabled {
		return blockedFiles{}, nil
	}
	return compileBlockedPatterns(o.BlockedPatterns)
}
