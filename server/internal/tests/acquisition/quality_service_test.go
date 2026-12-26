package acquisition_test

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	"magpie/internal/apptest"
	"magpie/internal/clients/fakes"
	"magpie/internal/database"
	"magpie/internal/domain"
	"magpie/internal/repositories"
	"magpie/internal/services"
	"magpie/internal/settings"
	"magpie/internal/utils/decision"
	"magpie/internal/utils/parse"

	"github.com/bwees/gusset"
	"github.com/bwees/gusset/apperr"
)

const webTierTrashScore = 1700

// newQualityApp is an application with the quality model, and without the presets of the first start.
func newQualityApp(t *testing.T, constructors ...any) *apptest.App {
	t.Helper()
	a := apptest.New(t, append(constructors,
		fakes.NewTMDB, services.NewQualityImportService, services.NewQualityService, func() *rescorer { return &rescorer{} },
	)...)
	err := a.DB().Write(context.Background(), func(ctx context.Context) error {
		_, err := database.Tables(ctx, a.DB()).Profiles.AllRows().Delete(ctx)
		return errors.Join(
			err,
			repositories.DefaultProfileKey.Set(ctx, a.Get[*settings.Store](), ""),
			repositories.PresetsSeededKey.Set(ctx, a.Get[*settings.Store](), false),
		)
	})
	if err != nil {
		t.Fatal(err)
	}
	return a
}

// rescorer takes the jobs of CutoffService, which needs the other contexts.
type rescorer struct{}

func (*rescorer) RegisterHandlers(h *gusset.Handlers) {
	h.Job(func(context.Context, services.RescoreFiles) error { return nil })
}

func newQualityService(t *testing.T) *services.QualityService {
	t.Helper()
	return newQualityApp(t).Get[*services.QualityService]()
}

func names(summaries []domain.ProfileSummary) []string {
	out := make([]string, 0, len(summaries))
	for _, s := range summaries {
		out = append(out, s.Name)
	}
	return out
}

func TestFirstRunCreatesThePresetsWith1080pAsDefault(t *testing.T) {
	ctx := context.Background()
	s := newQualityService(t)

	if err := s.OnStart(ctx); err != nil {
		t.Fatal(err)
	}
	profiles, err := s.Profiles(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if got := names(profiles); !slices.Equal(got, []string{"1080p", "2160p", "720p"}) {
		t.Fatalf("profiles = %v", got)
	}
	cfg, err := s.Settings(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if profiles[0].Preset != domain.Preset1080p || cfg.DefaultProfile != profiles[0].ID {
		t.Errorf("default = %s, want the 1080p preset %s", cfg.DefaultProfile, profiles[0].ID)
	}

	p, err := s.Profile(ctx, profiles[0].ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(p.Items) != 1 || p.Cutoff != 0 || !p.Items[0].Allowed || p.CutoffFormatScore != 0 {
		t.Errorf("1080p preset = %+v, want one allowed group that is the cutoff, upgrade-until 0", p)
	}
	var sources []string
	for _, q := range p.Items[0].Qualities {
		sources = append(sources, q.Name)
	}
	if want := []string{"WEBDL-1080p", "Bluray-1080p", "HDTV-1080p", "WEBRip-1080p", "Remux-1080p"}; !slices.Equal(sources, want) {
		t.Errorf("1080p group = %v, want %v", sources, want)
	}

	if err := s.DeleteProfile(ctx, profiles[1].ID); err != nil {
		t.Fatal(err)
	}
	if err := s.OnStart(ctx); err != nil {
		t.Fatal(err)
	}
	if again, _ := s.Profiles(ctx); len(again) != 2 {
		t.Errorf("second start recreated presets: %v", names(again))
	}
}

func TestFromPresetAttachesTrashScores(t *testing.T) {
	ctx := context.Background()
	s := newQualityService(t)
	tier, err := s.CreateFormat(ctx, decision.CustomFormat{
		Name:        "WEB Tier 01",
		TrashID:     "c20f169ef63c5f40c2def54abaf4438e",
		TrashScores: map[string]int{services.TrashDefaultScoreSet: webTierTrashScore},
		Specs:       []domain.FormatSpec{{Kind: domain.SpecReleaseGroup, Value: `^FLUX$`}},
	})
	if err != nil {
		t.Fatal(err)
	}

	p, err := s.CreateFromPreset(ctx, domain.Preset2160p)
	if err != nil {
		t.Fatal(err)
	}
	if p.Name != "2160p" || p.Preset != domain.Preset2160p {
		t.Errorf("profile = %s %s", p.Name, p.Preset)
	}
	want := []domain.FormatScore{{Format: tier.ID, Name: tier.Name, Score: webTierTrashScore}}
	if !slices.Equal(p.FormatScores, want) {
		t.Errorf("scores = %+v, want %+v", p.FormatScores, want)
	}
	if _, err := s.CreateFromPreset(ctx, domain.Preset2160p); !errors.Is(err, domain.ErrNameTaken) {
		t.Errorf("second 2160p err = %v, want ErrNameTaken", err)
	}
	if _, err := s.CreateFromPreset(ctx, "480P"); !errors.Is(err, domain.ErrInvalidProfile) {
		t.Errorf("unknown preset err = %v, want ErrInvalidProfile", err)
	}
}

func titleSpec(regex string) domain.FormatSpec {
	return domain.FormatSpec{Kind: domain.SpecReleaseTitle, Value: regex}
}

func validProfile(name string) domain.Profile {
	return domain.Profile{
		Name:           name,
		UpgradeAllowed: true,
		Items: []domain.ProfileItem{
			{
				Group: &domain.QualityGroup{ID: domain.FirstGroupID, Name: "WEB 1080p"}, Allowed: true,
				Qualities: []domain.Quality{profileQuality(parse.QualityWEBDL1080p), profileQuality(parse.QualityWEBRip1080p)},
			},
			{Qualities: []domain.Quality{profileQuality(parse.QualityBluray1080p)}},
		},
		PropersMode: domain.PropersPreferAndUpgrade,
	}
}

func TestProfileValidation(t *testing.T) {
	ctx := context.Background()
	s := newQualityService(t)
	if _, err := s.CreateProfile(ctx, validProfile("Mine")); err != nil {
		t.Fatal(err)
	}

	cases := map[string]struct {
		edit func(*domain.Profile)
		want error
	}{
		"name taken, any case": {func(p *domain.Profile) { p.Name = "MINE" }, domain.ErrNameTaken},
		"empty name":           {func(p *domain.Profile) { p.Name = " " }, domain.ErrInvalidProfile},
		"no items":             {func(p *domain.Profile) { p.Items = nil }, domain.ErrInvalidProfile},
		"cutoff not allowed":   {func(p *domain.Profile) { p.Cutoff = 1 }, domain.ErrInvalidProfile},
		"cutoff out of range":  {func(p *domain.Profile) { p.Cutoff = 2 }, domain.ErrInvalidProfile},
		"min above preferred": {func(p *domain.Profile) {
			p.Items[0].Sizes = domain.SizeLimits{MinMBPerMin: 20, PreferredMBPerMin: 10, MaxMBPerMin: 30}
		}, domain.ErrInvalidProfile},
		"preferred above max": {func(p *domain.Profile) {
			p.Items[0].Sizes = domain.SizeLimits{MinMBPerMin: 1, PreferredMBPerMin: 40, MaxMBPerMin: 30}
		}, domain.ErrInvalidProfile},
		"quality twice": {func(p *domain.Profile) {
			p.Items = append(p.Items, domain.ProfileItem{Qualities: []domain.Quality{profileQuality(parse.QualityWEBDL1080p)}})
		}, domain.ErrInvalidProfile},
		"unknown quality": {func(p *domain.Profile) {
			p.Items = append(p.Items, domain.ProfileItem{Qualities: []domain.Quality{{ID: 13}}})
		}, domain.ErrInvalidProfile},
		"single item with two qualities": {func(p *domain.Profile) {
			p.Items[1].Qualities = append(p.Items[1].Qualities, profileQuality(parse.QualityHDTV1080p))
		}, domain.ErrInvalidProfile},
		"unknown propers mode": {func(p *domain.Profile) { p.PropersMode = "SOMETIMES" }, domain.ErrInvalidProfile},
		"unknown format": {func(p *domain.Profile) {
			p.FormatScores = []domain.FormatScore{{Format: "nope", Score: 1}}
		}, domain.ErrInvalidProfile},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			p := validProfile("Other")
			tc.edit(&p)
			if _, err := s.CreateProfile(ctx, p); !errors.Is(err, tc.want) {
				t.Errorf("err = %v, want %v", err, tc.want)
			}
		})
	}
}

func TestEditingATrashScoreMarksItOverridden(t *testing.T) {
	ctx := context.Background()
	s := newQualityService(t)
	tier, err := s.CreateFormat(ctx, decision.CustomFormat{
		Name:        "WEB Tier 01",
		TrashID:     "c20f169ef63c5f40c2def54abaf4438e",
		TrashScores: map[string]int{services.TrashDefaultScoreSet: webTierTrashScore},
		Specs:       []domain.FormatSpec{{Kind: domain.SpecReleaseGroup, Value: `^FLUX$`}},
	})
	if err != nil {
		t.Fatal(err)
	}
	p, err := s.CreateFromPreset(ctx, domain.Preset1080p)
	if err != nil {
		t.Fatal(err)
	}

	p.FormatScores = []domain.FormatScore{{Format: tier.ID, Score: webTierTrashScore + 1}}
	if p, err = s.UpdateProfile(ctx, p); err != nil {
		t.Fatal(err)
	}
	if !p.FormatScores[0].UserOverride {
		t.Error("changed score not marked as a user override")
	}

	p.FormatScores = []domain.FormatScore{{Format: tier.ID, Score: webTierTrashScore}}
	if p, err = s.UpdateProfile(ctx, p); err != nil {
		t.Fatal(err)
	}
	if p.FormatScores[0].UserOverride {
		t.Error("score set back to TRaSH's value still marked as an override")
	}
}

func TestCustomFormatValidation(t *testing.T) {
	ctx := context.Background()
	s := newQualityService(t)
	f, err := s.CreateFormat(ctx, decision.CustomFormat{Name: "x265", Specs: []domain.FormatSpec{titleSpec(`x265`)}})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.CreateFormat(ctx, decision.CustomFormat{Name: "X265", Specs: []domain.FormatSpec{titleSpec(`x`)}}); !errors.Is(err, domain.ErrNameTaken) {
		t.Errorf("duplicate name err = %v", err)
	}
	if _, err := s.CreateFormat(ctx, decision.CustomFormat{Name: "Broken", Specs: []domain.FormatSpec{titleSpec(`(`)}}); !errors.Is(err, decision.ErrInvalidFormat) {
		t.Errorf("bad regex err = %v", err)
	}
	if _, err := s.CreateFormat(ctx, decision.CustomFormat{Name: ""}); !errors.Is(err, decision.ErrInvalidFormat) {
		t.Errorf("empty name err = %v", err)
	}
	f.Specs = []domain.FormatSpec{titleSpec(`[xh]\.?265`)}
	if _, err := s.UpdateFormat(ctx, f); err != nil {
		t.Fatal(err)
	}
	if err := s.DeleteFormat(ctx, f.ID); err != nil {
		t.Fatal(err)
	}
	if err := s.DeleteFormat(ctx, f.ID); !errors.Is(err, apperr.ErrNotFound) {
		t.Errorf("second delete err = %v", err)
	}
}

func TestBlockTermScoresMinus10000InEveryProfile(t *testing.T) {
	ctx := context.Background()
	a := newQualityApp(t)
	s := a.Get[*services.QualityService]()
	if err := s.OnStart(ctx); err != nil {
		t.Fatal(err)
	}

	f, err := s.BlockTerm(ctx, "HC.Subs")
	if err != nil {
		t.Fatal(err)
	}
	profiles, _ := s.Profiles(ctx)
	for _, summary := range profiles {
		sp, err := a.Get[*repositories.QualityRepository]().ScoringProfile(ctx, summary.ID)
		if err != nil {
			t.Fatal(err)
		}
		if got := scoreOf(sp.Profile(), f.ID); got != services.BlockTermScore {
			t.Errorf("%s score = %d, want %d", summary.Name, got, services.BlockTermScore)
		}
		for release, want := range map[string]int{
			"Movie.Title.2024.1080p.WEB-DL.HC.Subs.H.264-GRP": services.BlockTermScore,
			"Movie.Title.2024.1080p.WEB-DL.HCxSubs.H.264-GRP": 0,
		} {
			parsed, err := parse.ParseRelease(release, domain.MediaKindMovie)
			if err != nil {
				t.Fatal(err)
			}
			if got := decision.Evaluate(decision.ReleaseFacts{Release: parsed}, sp).Score; got != want {
				t.Errorf("%s scores %d under %s, want %d: the term must match literally", release, got, summary.Name, want)
			}
		}
	}
	if _, err := s.BlockTerm(ctx, "  "); !errors.Is(err, decision.ErrInvalidFormat) {
		t.Errorf("blank term err = %v", err)
	}
}

func scoreOf(p domain.Profile, id domain.CustomFormatID) int {
	for _, s := range p.FormatScores {
		if s.Format == id {
			return s.Score
		}
	}
	return 0
}

func TestQualitySettings(t *testing.T) {
	ctx := context.Background()
	s := newQualityService(t)

	cfg, err := s.Settings(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.DefaultDelay != 0 || cfg.SettleWindow != domain.DefaultSettleWindow || !cfg.TrashSyncEnabled {
		t.Errorf("defaults = %+v", cfg)
	}

	p, err := s.CreateProfile(ctx, validProfile("Mine"))
	if err != nil {
		t.Fatal(err)
	}
	valid := services.QualitySettings{DefaultProfile: p.ID, DefaultDelay: 2 * time.Hour, SettleWindow: time.Minute}
	if _, err := s.UpdateSettings(ctx, valid); err != nil {
		t.Fatal(err)
	}
	if got, _ := s.Settings(ctx); got != valid {
		t.Errorf("settings = %+v, want %+v", got, valid)
	}

	invalid := map[string]services.QualitySettings{
		"missing profile":  {DefaultProfile: "nope", SettleWindow: time.Minute},
		"delay too long":   {DefaultProfile: p.ID, DefaultDelay: 25 * time.Hour, SettleWindow: time.Minute},
		"negative delay":   {DefaultProfile: p.ID, DefaultDelay: -time.Minute, SettleWindow: time.Minute},
		"settle too short": {DefaultProfile: p.ID, SettleWindow: time.Second},
		"settle too long":  {DefaultProfile: p.ID, SettleWindow: 3 * time.Minute},
	}
	for name, cfg := range invalid {
		if _, err := s.UpdateSettings(ctx, cfg); !errors.Is(err, domain.ErrInvalidSettings) {
			t.Errorf("%s: err = %v, want ErrInvalidSettings", name, err)
		}
	}

	if err := s.DeleteProfile(ctx, p.ID); !errors.Is(err, domain.ErrDefaultProfile) {
		t.Errorf("deleting the default err = %v, want ErrDefaultProfile", err)
	}
}
