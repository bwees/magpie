package services

import (
	"maps"
	"slices"
	"strconv"
	"testing"

	"magpie/internal/domain"
)

func TestVAAPIQualityRateControlGetsTheBitrateItRequires(t *testing.T) {
	const capKbps = 10000
	balanced := strconv.Itoa(domain.Calibration.Encoders[EncoderHEVCVAAPI].Presets[domain.PresetBalanced])

	capped, err := encoderArgs(EncoderHEVCVAAPI, domain.PresetBalanced, nil, capKbps)
	if err != nil || capped["rc_mode"] != "QVBR" || capped["global_quality"] != balanced || capped["b:v"] != "10000k" {
		t.Fatalf("capped VAAPI args = %v, %v; want QVBR at %s with b:v 10000k", capped, err, balanced)
	}
	uncapped, err := encoderArgs(EncoderHEVCVAAPI, domain.PresetBalanced, nil, 0)
	if _, hasQuality := uncapped["global_quality"]; err != nil || uncapped["rc_mode"] != "CQP" || uncapped["qp"] != balanced || hasQuality {
		t.Fatalf("uncapped VAAPI args = %v, %v; want CQP with qp %s", uncapped, err, balanced)
	}
	nvenc, err := encoderArgs(EncoderHEVCNVENC, domain.PresetBalanced, nil, capKbps)
	if want := domain.Calibration.Encoders[EncoderHEVCNVENC].Args["b:v"]; err != nil || nvenc["b:v"] != want {
		t.Fatalf("NVENC args = %v, %v; want its calibrated b:v %q kept", nvenc, err, want)
	}
}

func TestQSVQualityRateControlTargetsJustUnderTheCap(t *testing.T) {
	const capKbps = 10000
	balanced := strconv.Itoa(domain.Calibration.Encoders[EncoderHEVCQSV].Presets[domain.PresetBalanced])

	capped, err := encoderArgs(EncoderHEVCQSV, domain.PresetBalanced, nil, capKbps)
	if err != nil || capped["global_quality"] != balanced || capped["b:v"] != "9999k" {
		t.Fatalf("capped QSV args = %v, %v; want global_quality %s with b:v 9999k, since b:v equal to -maxrate means CBR", capped, err, balanced)
	}
	uncapped, err := encoderArgs(EncoderHEVCQSV, domain.PresetBalanced, nil, 0)
	if _, hasTarget := uncapped["b:v"]; err != nil || uncapped["global_quality"] != balanced || hasTarget {
		t.Fatalf("uncapped QSV args = %v, %v; want global_quality %s and no b:v", uncapped, err, balanced)
	}
	av1, err := encoderArgs(EncoderAV1QSV, domain.PresetBalanced, nil, capKbps)
	if _, hasTarget := av1["b:v"]; err != nil || hasTarget {
		t.Fatalf("av1_qsv args = %v, %v; want no b:v until it is tested on hardware", av1, err)
	}
}

func TestEveryEncoderHasACalibrationForEveryPreset(t *testing.T) {
	for _, byTarget := range encoders {
		for _, encoder := range byTarget {
			cal, ok := domain.Calibration.Encoders[encoder]
			if !ok {
				t.Fatalf("%s has no calibration", encoder)
			}
			values := []int{}
			for _, preset := range domain.TranscodePreset("").Values() {
				value, ok := cal.Presets[preset]
				if !ok || !cal.Quality.Contains(value) {
					t.Fatalf("%s %s = %d, want a value in %d–%d", encoder, preset, value, cal.Quality.Min, cal.Quality.Max)
				}
				values = append(values, value)
			}
			if !slices.IsSorted(values) || len(slices.Compact(slices.Clone(values))) != len(values) {
				t.Fatalf("%s values %v don't fall from Archive to Small quality", encoder, values)
			}
		}
	}
	if keys := slices.Collect(maps.Keys(domain.Calibration.Encoders)); len(keys) != len(encoders)*len(domain.TargetCodec("").Values()) {
		t.Fatalf("calibrated encoders %v, want one per vendor and target", keys)
	}
}

func TestKeptTracksKeepAllAudioWhenNoneIsWanted(t *testing.T) {
	info := domain.MediaInfo{Streams: []domain.Stream{
		{Index: 0, Kind: domain.StreamVideo},
		{Index: 1, Kind: domain.StreamAudio, Language: "en"},
		{Index: 2, Kind: domain.StreamAudio, Language: "ja"},
		{Index: 3, Kind: domain.StreamSubtitle, Language: "en"},
	}}
	audio, subs := keptTracks(info, keptLanguages{Languages: []domain.Language{"de"}})
	if !slices.Equal(audio, []int{1, 2}) || len(subs) != 0 {
		t.Fatalf("kept audio %v subs %v, want all audio and no subs", audio, subs)
	}
}
