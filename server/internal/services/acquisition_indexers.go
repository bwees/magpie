package services

import (
	"time"

	"magpie/internal/domain"
)

func DefaultIndexerSettings() domain.IndexerSettings {
	return domain.IndexerSettings{Priority: domain.DefaultIndexerPriority, MinSeeders: domain.DefaultMinSeeders, SeedingOverride: domain.OverrideUseGlobal}
}

// mergeIndexerSync applies Prowlarr's list to the stored indexers and returns the rows to save.
// New indexers get default settings, listed ones get fresh caps and health, and unlisted ones are
// marked gone without losing their settings.
func mergeIndexerSync(stored []domain.Indexer, listed []domain.ProwlarrIndexer, now time.Time) []domain.Indexer {
	byID := make(map[int]domain.Indexer, len(stored))
	for _, ix := range stored {
		byID[ix.ProwlarrID] = ix
	}

	changed := make([]domain.Indexer, 0, len(listed))
	for _, remote := range listed {
		ix, known := byID[remote.ID]
		if !known {
			ix = domain.Indexer{ProwlarrID: remote.ID, Settings: DefaultIndexerSettings()}
		}
		delete(byID, remote.ID)
		changed = append(changed, ix.Refresh(remote, now))
	}

	for _, ix := range byID {
		if ix.Status == domain.IndexerGone {
			continue
		}
		ix.Status = domain.IndexerGone
		ix.SyncedAt = now
		changed = append(changed, ix)
	}
	return changed
}
