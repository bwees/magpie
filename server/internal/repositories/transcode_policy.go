package repositories

import (
	"magpie/internal/domain"
	"magpie/internal/owner"
	"magpie/internal/settings"
)

var PolicyKey = settings.NewKey(owner.Transcode, "policy", domain.TranscodePolicy{
	Enabled:     true,
	TargetCodec: domain.TargetHEVC10,
	Preset:      domain.PresetHigh,
	CapsMbps: map[domain.ResolutionClass]int{
		domain.Resolution2160: domain.DefaultCap2160Mbps,
		domain.Resolution1080: domain.DefaultCap1080Mbps,
		domain.Resolution720:  domain.DefaultCap720Mbps,
		domain.ResolutionSD:   domain.DefaultCapSDMbps,
	},
	SkipAlreadyTarget: true,
	SkipLowBitrate:    true,
	LowBitratePct:     domain.DefaultLowBitratePct,
	MinSavingPct:      domain.DefaultMinSavingPct,
	EncoderOverrides:  map[string]int{},
})
