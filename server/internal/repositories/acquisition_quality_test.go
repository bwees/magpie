package repositories_test

import (
	"context"
	"reflect"
	"slices"
	"testing"

	"magpie/internal/database/databasetest"
	"magpie/internal/domain"
	"magpie/internal/repositories"
	"magpie/internal/seeds"
	"magpie/internal/settings"
	"magpie/internal/utils/parse"
)

// detailedProfile has a group, a single quality, sizes, every score field and two format scores (in the order of
// the format names), so a store that drops any of them fails the round trip.
func detailedProfile() domain.Profile {
	sizes := domain.SizeLimits{MinMBPerMin: 12.5, PreferredMBPerMin: 1999, MaxMBPerMin: 2000}
	return domain.Profile{
		ID: domain.NewID[domain.ProfileID](), Name: "1080p", UpgradeAllowed: true, Preset: domain.Preset1080p,
		Items: []domain.ProfileItem{
			{
				Group: &domain.QualityGroup{ID: domain.FirstGroupID, Name: "WEB 1080p"}, Allowed: true, Sizes: sizes,
				Qualities: []domain.Quality{
					{ID: 3, Name: "WEBDL-1080p", Source: "WEBDL", Resolution: 1080}, {ID: 15, Name: "WEBRip-1080p", Source: "WEBRIP", Resolution: 1080},
				},
			},
			{Qualities: []domain.Quality{{ID: 7, Name: "Bluray-1080p", Source: "BLURAY", Resolution: 1080}}, Sizes: sizes},
		},
		CutoffFormatScore: 2000, MinUpgradeFormatScore: 100, PropersMode: domain.PropersDoNotPrefer,
		FormatScores: []domain.FormatScore{
			{Format: domain.NewID[domain.CustomFormatID](), Name: "BR-DISK", Score: -10000},
			{Format: domain.NewID[domain.CustomFormatID](), Name: "WEB Tier 01", Score: 1700, UserOverride: true},
		},
		TrashProfileID: "e8c5acb741363a0dbda67d3978f4912f", TrashScoreSet: "default",
	}
}

func TestAProfileKeepsAllItsFields(t *testing.T) {
	d := databasetest.Open(t)
	want := detailedProfile()
	seeds.NewAcquisition(t, d).PutProfile(want)

	got, err := repositories.NewQualityRepository(d, settings.NewStore(d)).Profile(context.Background(), want.ID)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("Profile =\n%+v\nwant\n%+v", got, want)
	}
}

func TestProfilesAreSummariesInTheOrderOfTheirNames(t *testing.T) {
	d := databasetest.Open(t)
	full := detailedProfile()
	archive := domain.Profile{ID: domain.NewID[domain.ProfileID](), Name: "archive"}
	uhd := domain.Profile{ID: domain.NewID[domain.ProfileID](), Name: "UHD", UpgradeAllowed: true}
	acquisition := seeds.NewAcquisition(t, d)
	for _, p := range []domain.Profile{uhd, archive, full} {
		acquisition.PutProfile(p)
	}

	got, err := repositories.NewQualityRepository(d, settings.NewStore(d)).Profiles(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	want := []domain.ProfileSummary{
		{ID: full.ID, Name: full.Name, UpgradeAllowed: true, Preset: full.Preset, TrashProfileID: full.TrashProfileID},
		{ID: archive.ID, Name: archive.Name},
		{ID: uhd.ID, Name: uhd.Name, UpgradeAllowed: true},
	}
	if !slices.Equal(got, want) {
		t.Errorf("Profiles = %+v, want %+v", got, want)
	}
}

func TestDefaultProfileIsEmptyUntilOneIsSet(t *testing.T) {
	d := databasetest.Open(t)
	repo := repositories.NewQualityRepository(d, settings.NewStore(d))
	if got, err := repo.DefaultProfile(context.Background()); err != nil || got != "" {
		t.Errorf("DefaultProfile = %q, %v before one is set, want empty", got, err)
	}
	id := domain.NewID[domain.ProfileID]()
	seeds.NewAcquisition(t, d).SetDefaultProfile(id)
	if got, err := repo.DefaultProfile(context.Background()); err != nil || got != id {
		t.Errorf("DefaultProfile = %q, %v, want %q", got, err, id)
	}
}

type qualityTableRow struct {
	ID         int
	Name       string
	Source     string
	Resolution int
	Modifier   string
}

func TestQualitiesTableHoldsRadarrsThirtyIDs(t *testing.T) {
	d := databasetest.Open(t)
	var rows []qualityTableRow
	if err := d.Conn(context.Background()).Table("acquisition_qualities").Order("id").Find(&rows).Error; err != nil {
		t.Fatal(err)
	}
	catalogue := parse.Qualities()
	if len(rows) != len(catalogue) {
		t.Fatalf("%d qualities, want %d", len(rows), len(catalogue))
	}
	for i, q := range catalogue {
		want := qualityTableRow{int(q.ID), q.Name, string(q.Source), int(q.Resolution), string(q.Modifier)}
		if rows[i] != want {
			t.Errorf("row %d = %+v, want %+v", i, rows[i], want)
		}
	}
}
