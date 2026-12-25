package acquisition

import (
	"errors"
	"fmt"
	"time"

	"magpie/internal/platform/owner"
	"magpie/internal/platform/settings"

	"github.com/bwees/gusset/apperr"
)

// Defaults and ranges from 12-settings › Indexers and 01-architecture › Background work.
const (
	DefaultIndexerSyncInterval = time.Hour
	MinIndexerSyncInterval     = 15 * time.Minute
	MaxIndexerSyncInterval     = 24 * time.Hour

	DefaultSearchTimeout = 60 * time.Second
	MinSearchTimeout     = 10 * time.Second
	MaxSearchTimeout     = 120 * time.Second

	DefaultResultCache = 30 * time.Minute
	MaxResultCache     = 120 * time.Minute
)

var ErrInvalidIndexerOptions = apperr.New(apperr.KindInvalid, "invalid_indexer_options", "the indexer options are not valid")

// invalid is kind with every problem in its text, or nil without a problem.
func invalid(kind *apperr.Error, problems []error) error {
	if len(problems) == 0 {
		return nil
	}
	return kind.With("%s", errors.Join(problems...))
}

// IndexerOptions apply to every indexer.
type IndexerOptions struct {
	SyncInterval  settings.Duration `json:"syncInterval"`
	SearchTimeout settings.Duration `json:"searchTimeout"` // per indexer
	ResultCache   settings.Duration `json:"resultCache"`   // per (indexer, query); 0 turns the cache off
}

var IndexerOptionsKey = settings.NewKey(owner.Acquisition, "indexers", IndexerOptions{
	SyncInterval:  settings.Duration(DefaultIndexerSyncInterval),
	SearchTimeout: settings.Duration(DefaultSearchTimeout),
	ResultCache:   settings.Duration(DefaultResultCache),
})

// MaximumSizeKey caps every release's size in bytes, whatever its profile says; 0 means no cap.
var MaximumSizeKey = settings.NewKey(owner.Acquisition, "maximumSize", int64(0))

func (o IndexerOptions) Validate() error {
	var errs []error
	if !within(o.SyncInterval.Std(), MinIndexerSyncInterval, MaxIndexerSyncInterval) {
		errs = append(errs, fmt.Errorf("sync interval must be %s-%s", MinIndexerSyncInterval, MaxIndexerSyncInterval))
	}
	if !within(o.SearchTimeout.Std(), MinSearchTimeout, MaxSearchTimeout) {
		errs = append(errs, fmt.Errorf("search timeout must be %s-%s", MinSearchTimeout, MaxSearchTimeout))
	}
	if !within(o.ResultCache.Std(), 0, MaxResultCache) {
		errs = append(errs, fmt.Errorf("result cache must be 0-%s", MaxResultCache))
	}
	return invalid(ErrInvalidIndexerOptions, errs)
}

func within(d, lowest, highest time.Duration) bool {
	return d >= lowest && d <= highest
}
