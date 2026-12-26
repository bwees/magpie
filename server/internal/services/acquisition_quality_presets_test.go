package services

import (
	"slices"
	"testing"

	"magpie/internal/domain"
	"magpie/internal/utils/decision"
	"magpie/internal/utils/parse"
)

func TestEachPresetAllowsEverySourceOfItsResolution(t *testing.T) {
	for _, tc := range []struct {
		preset           domain.QualityPreset
		allowed, refused []string
	}{
		{
			domain.Preset720p,
			[]string{"720p.WEB-DL.DDP5.1.H.264", "720p.BluRay.x264", "720p.HDTV.x264", "720p.WEBRip.x264"},
			[]string{"1080p.WEB-DL.DDP5.1.H.264", "2160p.WEB-DL.DDP5.1.H.265"},
		},
		{
			domain.Preset1080p,
			[]string{"1080p.WEB-DL.DDP5.1.H.264", "1080p.WEBRip.x264", "1080p.HDTV.x264", "1080p.BluRay.x264", "1080p.BluRay.REMUX.AVC.DTS-HD.MA.5.1"},
			[]string{"720p.WEB-DL.DDP5.1.H.264", "2160p.WEB-DL.DDP5.1.H.265"},
		},
		{
			domain.Preset2160p,
			[]string{"2160p.WEB-DL.DDP5.1.H.265", "2160p.WEBRip.x265", "2160p.BluRay.x265", "2160p.BluRay.REMUX.HEVC.DTS-HD.MA.5.1", "2160p.HDTV.x265"},
			[]string{"1080p.WEB-DL.DDP5.1.H.264", "1080p.BluRay.REMUX.AVC.DTS-HD.MA.5.1"},
		},
	} {
		t.Run(string(tc.preset), func(t *testing.T) {
			profile := decision.NewScoringProfile(PresetProfile(tc.preset), nil)
			evaluate := func(name string) decision.Evaluation {
				release, err := parse.ParseRelease("Movie.Title.2024."+name+"-GRP", domain.MediaKindMovie)
				if err != nil {
					t.Fatal(err)
				}
				return decision.Evaluate(decision.ReleaseFacts{Release: release}, profile)
			}
			for _, name := range tc.allowed {
				got := evaluate(name)
				if !got.Allowed || got.QualityRank != 1 {
					t.Errorf("%s: %+v, want allowed in the preset's one group", name, got)
				}
				if !got.CutoffMet {
					t.Errorf("%s: cutoff not met, want every source at the resolution to meet it", name)
				}
			}
			for _, name := range tc.refused {
				if evaluate(name).Allowed {
					t.Errorf("%s allowed by %s preset", name, tc.preset)
				}
			}
		})
	}
}

// Seed acquisition #31: the 1080p preset refuses 2160p and ranks by CF score inside its one group.
func TestThe1080pPresetRefuses2160pAndRanksSourcesByScore(t *testing.T) {
	const webScore, blurayScore = 1700, 300
	p := PresetProfile(domain.Preset1080p)
	var formats []decision.CompiledFormat
	for group, score := range map[string]int{"FLUX": webScore, "GRP": blurayScore} {
		format := decision.CustomFormat{
			ID: domain.CustomFormatID(group), Name: group, Specs: []domain.FormatSpec{{Kind: domain.SpecReleaseGroup, Value: "^" + group + "$"}},
		}
		compiled, err := decision.CompileFormat(format)
		if err != nil {
			t.Fatal(err)
		}
		formats = append(formats, compiled)
		p.FormatScores = append(p.FormatScores, domain.FormatScore{Format: format.ID, Name: group, Score: score})
	}
	in := decision.DecisionInput{
		Trigger: domain.TriggerInteractive, Profile: decision.NewScoringProfile(p, formats),
		Title: domain.Title{Kind: domain.MediaKindMovie, Name: "Movie Title", Year: 2024, RuntimeMinutes: 120},
	}
	item := func(name string) domain.TorznabItem {
		return domain.TorznabItem{Title: name, SizeBytes: 8 << 30, Seeders: 50}
	}

	decided := in.DecideAll([]domain.TorznabItem{
		item("Movie.Title.2024.2160p.WEB-DL.DDP5.1.H.265-FLUX"),
		item("Movie.Title.2024.1080p.BluRay.x264-GRP"),
		item("Movie.Title.2024.1080p.WEB-DL.DDP5.1.H.264-FLUX"),
	}, domain.Indexer{Status: domain.IndexerOK, Settings: DefaultIndexerSettings()})

	uhd, bluray, web := decided[0], decided[1], decided[2]
	if !slices.ContainsFunc(uhd.Rejections, func(r domain.Rejection) bool { return r.Reason == domain.RejectQualityNotAllowed }) {
		t.Errorf("WEB 2160p: %+v, want QUALITY_NOT_ALLOWED", uhd.Rejections)
	}
	if decision.InteractiveRanking.Compare(web, bluray) >= 0 {
		t.Error("the Bluray release ranks first, want the CF 1700 WEB release")
	}
}
