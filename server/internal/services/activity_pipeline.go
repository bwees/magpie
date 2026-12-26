package services

import (
	"math"

	"magpie/internal/domain"
)

// savedPercentOf is how much smaller the new file is, rounded; nil when the old size is unknown.
func savedPercentOf(oldSize, newSize int64) *int {
	if oldSize <= 0 {
		return nil
	}
	saved := int(math.Round(float64(oldSize-newSize) * domain.ActivityPercent / float64(oldSize)))
	return &saved
}
