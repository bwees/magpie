// Copyright (C) Magpie contributors.
// SPDX-License-Identifier: GPL-3.0-or-later

package parse

import (
	"slices"
	"testing"

	"magpie/internal/domain"
)

func TestFeatures(t *testing.T) {
	cases := []struct {
		name string
		want []Feature
	}{
		{"Movie.Title.2024.2160p.UHD.BluRay.REMUX.DV.HDR.HEVC.TrueHD.Atmos.7.1-GRP", []Feature{FeatureDolbyVision, FeatureHDR, FeatureAtmos, FeatureLosslessAudio}},
		{"Movie.Title.2024.2160p.WEB-DL.DDP5.1.Atmos.DoVi.H.265-GRP", []Feature{FeatureDolbyVision, FeatureAtmos}},
		{"Movie Title 2024 2160p WEB-DL DDP5 1 Atmos HDR10Plus HEVC-GRP", []Feature{FeatureHDR, FeatureAtmos}},
		{"Movie.Title.2024.2160p.BluRay.x265.10bit.HDR10+.DTS-HD.MA.7.1-GRP", []Feature{FeatureHDR, FeatureLosslessAudio}},
		{"Movie.Title.2024.2160p.Dolby.Vision.WEB.x265-GRP", []Feature{FeatureDolbyVision}},
		{"Movie.Title.2024.1080p.BluRay.FLAC.2.0.x264-GRP", []Feature{FeatureLosslessAudio}},
		{"Movie.Title.2024.1080p.BluRay.TrueHD7.1.x264-GRP", []Feature{FeatureLosslessAudio}},
		{"Movie.Title.2024.1080p.BluRay.DTS-HD.MA5.1.x264-GRP", []Feature{FeatureLosslessAudio}},
		{"Movie.Title.2024.1080p.BluRay.LPCM.2.0.x264-GRP", []Feature{FeatureLosslessAudio}},
		{"Movie.Title.2024.1080p.BluRay.DTS-X.7.1.x264-GRP", []Feature{FeatureLosslessAudio}},
		{"Movie.Title.2024.2160p.WEB.HLG.x265-GRP", []Feature{FeatureHDR}},
		{"Movie_Title_2024_2160p_WEB-DL_DV_HDR_TrueHD_Atmos-GRP", []Feature{FeatureDolbyVision, FeatureHDR, FeatureAtmos, FeatureLosslessAudio}},
		{"Movie.Title.2024.1080p.BluRay.DTS-HD.HRA.x264-GRP", []Feature{}},
		{"Movie.Title.2024.DVDRip.x264-GRP", []Feature{}},
		{"Movie.Title.2024.1080p.WEBRip.x264.AAC-GRP", []Feature{}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			r := mustParseRelease(t, c.name, domain.MediaKindMovie)
			requireFeatures(t, r.Features, c.want)
		})
	}
}

func TestEpisodeFeatures(t *testing.T) {
	r := mustParseRelease(t, "Series.Title.S01E05.2160p.WEB-DL.DDP5.1.Atmos.DV.HDR.H.265-GRP", domain.MediaKindSeries)
	requireFeatures(t, r.Features, []Feature{FeatureDolbyVision, FeatureHDR, FeatureAtmos})
}

func requireFeatures(t *testing.T, got, want []Feature) {
	t.Helper()
	if !slices.Equal(got, want) {
		t.Errorf("features = %v, want %v", got, want)
	}
}
