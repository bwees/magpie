package services

import (
	"context"
	"fmt"

	"magpie/internal/domain"
	"magpie/internal/owner"
	"magpie/internal/settings"

	"github.com/bwees/gusset/apperr"
)

var ErrInvalidSchedules = apperr.New(apperr.KindInvalid, "invalid_schedules", "the schedules are not valid")

// Schedules are the Settings → Automatic search rows Acquisition owns.
type Schedules struct {
	RSSInterval          settings.Duration `json:"rssInterval"`
	MissingSweepInterval settings.Duration `json:"missingSweepInterval"`
	CutoffSweepInterval  settings.Duration `json:"cutoffSweepInterval"`
}

var SchedulesKey = settings.NewKey(owner.Acquisition, "schedules", Schedules{
	RSSInterval:          settings.Duration(domain.DefaultRSSInterval),
	MissingSweepInterval: settings.Duration(domain.DefaultMissingSweepInterval),
	CutoffSweepInterval:  settings.Duration(domain.DefaultCutoffSweepInterval),
})

// SearchOnAddKey is Settings → Automatic search "Search when a title is added".
var SearchOnAddKey = settings.NewKey(owner.Acquisition, "searchOnAdd", true)

func (s *SearchService) Schedules(ctx context.Context) (Schedules, error) {
	return SchedulesKey.Get(ctx, s.settings)
}

func (s *SearchService) SetSchedules(ctx context.Context, schedules Schedules) error {
	if err := schedules.Validate(); err != nil {
		return err
	}
	return SchedulesKey.Set(ctx, s.settings, schedules)
}

func (s *SearchService) SearchOnAdd(ctx context.Context) (bool, error) {
	return SearchOnAddKey.Get(ctx, s.settings)
}

func (s *SearchService) SetSearchOnAdd(ctx context.Context, on bool) error {
	return SearchOnAddKey.Set(ctx, s.settings, on)
}

func (s Schedules) Validate() error {
	var errs []error
	if !within(s.RSSInterval.Std(), domain.MinRSSInterval, domain.MaxRSSInterval) {
		errs = append(errs, fmt.Errorf("RSS sync must be %s-%s", domain.MinRSSInterval, domain.MaxRSSInterval))
	}
	if !within(s.MissingSweepInterval.Std(), domain.MinMissingSweepInterval, domain.MaxMissingSweepInterval) {
		errs = append(errs, fmt.Errorf("the missing sweep must run every %s-%s", domain.MinMissingSweepInterval, domain.MaxMissingSweepInterval))
	}
	if !within(s.CutoffSweepInterval.Std(), domain.MinCutoffSweepInterval, domain.MaxCutoffSweepInterval) {
		errs = append(errs, fmt.Errorf("the cutoff-unmet sweep must run every %s-%s", domain.MinCutoffSweepInterval, domain.MaxCutoffSweepInterval))
	}
	return domain.Invalid(ErrInvalidSchedules, errs)
}
