package repositories_test

import (
	"context"
	"reflect"
	"slices"
	"testing"
	"time"

	"magpie/internal/database"
	"magpie/internal/database/databasetest"
	"magpie/internal/database/models"
	"magpie/internal/domain"
	"magpie/internal/repositories"
	"magpie/internal/seeds"
	"magpie/internal/settings"
	"magpie/internal/utils/decision"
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

func TestAFormatIsCompiledAgainOnlyAfterItChanges(t *testing.T) {
	d := databasetest.Open(t)
	profile := detailedProfile()
	seeds.NewAcquisition(t, d).PutProfile(profile)
	repo := repositories.NewQualityRepository(d, settings.NewStore(d))
	format := decision.CustomFormat{ID: domain.NewID[domain.CustomFormatID](), Name: "Group"}
	matches := func(group string) bool {
		scoring, err := repo.ScoringProfile(t.Context(), profile.ID)
		if err != nil {
			t.Fatal(err)
		}
		return len(decision.Evaluate(decision.ReleaseFacts{Release: parse.Release{Group: group}}, scoring).Formats) == 1
	}
	for _, group := range []string{"FIRST", "SECOND"} {
		format.Specs = slices.Repeat([]domain.FormatSpec{{Kind: domain.SpecReleaseGroup, Value: "^" + group + "$"}}, 200)
		err := d.Write(t.Context(), func(ctx context.Context) error { return repo.SaveFormat(ctx, format, time.Now()) })
		if err != nil {
			t.Fatal(err)
		}
		if !matches(group) {
			t.Errorf("the saved format doesn't match %s", group)
		}
	}

	compile := testing.AllocsPerRun(1, func() { _, _ = decision.CompileFormat(format) })
	load := testing.AllocsPerRun(1, func() { matches("SECOND") })
	if load >= compile {
		t.Errorf("an unchanged format took %.0f allocations to load, as many as the %.0f to compile it", load, compile)
	}
}

func TestQualitiesTableHoldsRadarrsThirtyIDs(t *testing.T) {
	d := databasetest.Open(t)
	rows, err := database.Tables(context.Background(), d).Qualities.OrderBy(&models.Qualities.ID).All(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	catalogue := parse.Qualities()
	if len(rows) != len(catalogue) {
		t.Fatalf("%d qualities, want %d", len(rows), len(catalogue))
	}
	for i, q := range catalogue {
		want := models.QualityRow{ID: int(q.ID), Name: q.Name, Source: string(q.Source), Resolution: int(q.Resolution), Modifier: string(q.Modifier)}
		if *rows[i] != want {
			t.Errorf("row %d = %+v, want %+v", i, *rows[i], want)
		}
	}
}
