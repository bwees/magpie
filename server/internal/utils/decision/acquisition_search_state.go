package decision

import (
	"magpie/internal/domain"
	"magpie/internal/utils/parse"
)

func releaseFeatures(features []parse.Feature) []domain.ReleaseFeature {
	out := make([]domain.ReleaseFeature, 0, len(features))
	for _, f := range features {
		out = append(out, domain.ReleaseFeature(f))
	}
	return out
}
