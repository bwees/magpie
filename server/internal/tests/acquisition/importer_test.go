package acquisition_test

import (
	"context"
	"maps"
	"testing"
	"time"

	"magpie/internal/domain"
	"magpie/internal/repositories"
	"magpie/internal/services"
	"magpie/internal/settings"
	"magpie/internal/utils/decision"
)

const (
	syncedFormatName = "x265 (HD)"
	syncedTrashID    = "trash-x265"
	migratedDelay    = 2 * time.Hour
	shorterDelay     = 15 * time.Minute
)

func TestImportedFormatsAndProfilesMergeByNameAndKeepTheirIDs(t *testing.T) {
	const (
		sonarrRemux, radarrRemux, radarrX265 domain.SourceKey = "sonarr:customformat:3", "radarr:customformat:5", "radarr:customformat:6"
		sonarrHD, radarrHD                   domain.SourceKey = "sonarr:qualityprofile:4", "radarr:qualityprofile:4"
	)
	ctx := context.Background()
	importer := newQualityApp(t).Get[*services.QualityImportService]()
	format := func(source domain.SourceKey, name string, spec domain.FormatSpec) domain.ImportCustomFormat {
		return domain.ImportCustomFormat{Source: source, Name: name, Specs: []domain.FormatSpec{spec}}
	}
	remux := domain.FormatSpec{Kind: domain.SpecQualityModifier, Name: "Remux", Value: "REMUX"}
	formats := []domain.ImportCustomFormat{
		format(sonarrRemux, "Remux Tier 01", remux), format(radarrRemux, "Remux Tier 01", remux), format(radarrX265, "x265 (HD)", titleSpec(`[xh][ .]?265`)),
	}

	ids, err := importer.ImportCustomFormats(ctx, formats)
	if err != nil {
		t.Fatal(err)
	}
	if len(ids) != len(formats) || ids[sonarrRemux] == "" || ids[sonarrRemux] != ids[radarrRemux] || ids[radarrX265] == ids[sonarrRemux] {
		t.Fatalf("formats = %v, want the two Remux sources on one format and x265 on another", ids)
	}
	if again, err := importer.ImportCustomFormats(ctx, formats); err != nil || !maps.Equal(ids, again) {
		t.Fatalf("formats of a second run = %v, %v, want %v", again, err, ids)
	}

	profile := func(source domain.SourceKey) domain.ImportQualityProfile {
		return domain.ImportQualityProfile{
			Source: source, Name: "HD-1080p", UpgradeAllowed: true, FormatScores: map[domain.CustomFormatID]int{ids[sonarrRemux]: 1700},
			Items: []domain.ImportProfileItem{{Qualities: []domain.Quality{{ID: 7}}, Allowed: true}, {Qualities: []domain.Quality{{ID: 3}}, Allowed: true}},
		}
	}
	profiles := []domain.ImportQualityProfile{profile(sonarrHD), profile(radarrHD)}
	got, err := importer.ImportQualityProfiles(ctx, profiles)
	if err != nil {
		t.Fatal(err)
	}
	if got[sonarrHD] == "" || got[sonarrHD] != got[radarrHD] {
		t.Fatalf("profiles = %v, want both HD-1080p sources on one profile", got)
	}
	if again, err := importer.ImportQualityProfiles(ctx, profiles); err != nil || !maps.Equal(got, again) {
		t.Fatalf("profiles of a second run = %v, %v, want %v", again, err, got)
	}
}

func TestImportedFormatNamedLikeASyncedOneKeepsTheSyncedOne(t *testing.T) {
	a := newQualityApp(t)
	ctx := context.Background()
	synced := decision.CustomFormat{
		ID: domain.NewID[domain.CustomFormatID](), Name: syncedFormatName, TrashID: syncedTrashID,
		Specs: []domain.FormatSpec{{Kind: domain.SpecReleaseTitle, Name: "x265", Value: "x265"}},
	}
	repo := a.Get[*repositories.QualityRepository]()
	if err := a.DB().Write(ctx, func(ctx context.Context) error { return repositories.SaveFormat(a.DB().Conn(ctx), synced, a.Now()) }); err != nil {
		t.Fatal(err)
	}

	got, err := a.Get[*services.QualityImportService]().ImportCustomFormats(ctx, []domain.ImportCustomFormat{{
		Source: "radarr:customformat:9", Name: "X265 (hd)",
		Specs: []domain.FormatSpec{{Kind: domain.SpecReleaseTitle, Name: "other", Value: "hevc"}},
	}})
	if err != nil {
		t.Fatal(err)
	}
	formats, err := repo.Formats(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if got["radarr:customformat:9"] != synced.ID || len(formats) != 1 || formats[0].TrashID != syncedTrashID || formats[0].Specs[0].Value != "x265" {
		t.Fatalf("got %v and formats %+v, want the synced format kept and reused", got, formats)
	}
}

func TestImportedProfileKeepsItsItemsCutoffAndScores(t *testing.T) {
	a := newQualityApp(t)
	ctx := context.Background()
	importer := a.Get[*services.QualityImportService]()
	formats, err := importer.ImportCustomFormats(ctx, []domain.ImportCustomFormat{{
		Source: "sonarr:customformat:1", Name: "Remux",
		Specs: []domain.FormatSpec{{Kind: domain.SpecQualityModifier, Name: "Remux", Value: "REMUX"}},
	}})
	if err != nil {
		t.Fatal(err)
	}
	remux := formats["sonarr:customformat:1"]
	sizes := domain.SizeLimits{MinMBPerMin: 1, PreferredMBPerMin: 100, MaxMBPerMin: 200}
	profiles, err := importer.ImportQualityProfiles(ctx, []domain.ImportQualityProfile{{
		Source: "sonarr:qualityprofile:6", Name: "Ultra-HD", UpgradeAllowed: true,
		Items: []domain.ImportProfileItem{
			{Group: "WEB 2160p", Qualities: []domain.Quality{{ID: 18}, {ID: 17}}, Allowed: true, Sizes: sizes},
			{Qualities: []domain.Quality{{ID: 31}}, Allowed: true, Sizes: sizes},
			{Qualities: []domain.Quality{{ID: 16}}, Allowed: false, Sizes: sizes},
		},
		Cutoff: 1, CutoffFormatScore: 500, FormatScores: map[domain.CustomFormatID]int{remux: 300},
	}})
	if err != nil {
		t.Fatal(err)
	}
	p, err := a.Get[*repositories.QualityRepository]().Profile(ctx, profiles["sonarr:qualityprofile:6"])
	if err != nil {
		t.Fatal(err)
	}
	if len(p.Items) != 3 || p.Items[0].Group == nil || p.Items[0].Group.Name != "WEB 2160p" || p.Cutoff != 1 || p.Items[1].Qualities[0].ID != 31 {
		t.Fatalf("profile = %+v, want the group first and Remux-2160p as cutoff", p)
	}
	if p.Items[2].Allowed || p.Items[1].Sizes != sizes || p.CutoffFormatScore != 500 {
		t.Fatalf("profile = %+v, want HDTV-2160p not allowed and sizes copied", p)
	}
	if len(p.FormatScores) != 1 || p.FormatScores[0].Format != remux || p.FormatScores[0].Score != 300 {
		t.Fatalf("scores = %+v, want Remux at 300", p.FormatScores)
	}
}

func TestImportedDelayIsTheShortestUntaggedOne(t *testing.T) {
	a := newQualityApp(t)
	ctx := context.Background()
	for range 2 {
		err := a.Get[*services.QualityImportService]().ImportDelayProfiles(ctx, []domain.ImportDelayProfile{
			{Source: "sonarr:delayprofile:1", Delay: migratedDelay},
			{Source: "radarr:delayprofile:1", Delay: shorterDelay + time.Minute},
			{Source: "radarr:delayprofile:2", Delay: shorterDelay - time.Minute, Tags: []string{"anime"}},
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	got, err := repositories.DefaultDelayKey.Get(ctx, a.Get[*settings.Store]())
	if err != nil {
		t.Fatal(err)
	}
	if got.Std() != shorterDelay+time.Minute {
		t.Fatalf("default delay = %v, want %v", got.Std(), shorterDelay+time.Minute)
	}
}

func TestImportedBlocklistRowsAreStoredOnceAsPermanentMigratedEntries(t *testing.T) {
	a := newQualityApp(t)
	ctx := context.Background()
	title := domain.NewID[domain.TitleID]()
	rows := []domain.ImportBlockedRelease{
		{Source: "sonarr:blocklist:1", Title: title, InfoHash: "ABCDEF", ReleaseName: "Show.S01E01-GRP", Indexer: "Tracker", At: a.Now()},
		{Source: "sonarr:blocklist:2", Title: title, ReleaseName: "Show.S01E02-GRP", Indexer: "Tracker", At: a.Now()},
	}
	importer := a.Get[*services.QualityImportService]()
	for range 2 {
		if err := importer.ImportBlocklist(ctx, rows); err != nil {
			t.Fatal(err)
		}
	}
	entries, err := a.Get[*repositories.AcquisitionRepository]().Blocklist(ctx, title)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 2 {
		t.Fatalf("entries = %+v, want 2", entries)
	}
	for _, e := range entries {
		if e.Reason != domain.BlocklistMigrated || e.ExpiresAt != nil {
			t.Fatalf("entry = %+v, want a permanent MIGRATED entry", e)
		}
		if e.ReleaseName == rows[0].ReleaseName && e.InfoHash != "abcdef" {
			t.Fatalf("hash = %q, want it lower-cased", e.InfoHash)
		}
	}
}
