package services

import (
	"slices"

	"magpie/internal/domain"
	"magpie/internal/repositories"
)

func IsMilestone(e domain.TimelineEntry) bool {
	return e.Severity == domain.SeverityError || slices.Contains(repositories.MilestoneTypes, e.Type)
}
