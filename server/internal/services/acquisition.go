package services

import (
	"context"
	"sync"
	"time"

	"magpie/internal/clients"
	"magpie/internal/domain"
)

// IndexerService keeps the indexers of Prowlarr.
type IndexerService struct {
	*Base
	prowlarr clients.Prowlarr

	mu       sync.Mutex
	lastSync IndexerSync
}

func NewIndexerService(base *Base, prowlarr clients.Prowlarr) *IndexerService {
	return &IndexerService{Base: base, prowlarr: prowlarr}
}

// IndexerSync is the outcome of the latest sync since the server started.
type IndexerSync struct {
	At  time.Time // zero until the first sync finishes
	Err error
}

// IndexerList is the Settings → Indexers view.
type IndexerList struct {
	Indexers []domain.Indexer // gone indexers left out
	WebURL   string           // Prowlarr's UI; "" when no connection is set up
	LastSync IndexerSync
}

// SyncIndexers pulls Prowlarr's indexer list and applies it. A failed pull changes no rows.
func (s *IndexerService) SyncIndexers(ctx context.Context) error {
	listed, err := s.prowlarr.Indexers(ctx)
	if err == nil {
		now := s.clock.Now().UTC()
		err = s.acquisition.ApplyIndexerSync(ctx, func(stored []domain.Indexer) []domain.Indexer {
			return mergeIndexerSync(stored, listed, now)
		})
	}
	s.mu.Lock()
	s.lastSync = IndexerSync{At: s.clock.Now().UTC(), Err: err}
	s.mu.Unlock()
	return err
}

func (s *IndexerService) LastIndexerSync() IndexerSync {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.lastSync
}

func (s *IndexerService) Indexers(ctx context.Context) (IndexerList, error) {
	indexers, err := s.acquisition.Indexers(ctx, false)
	if err != nil {
		return IndexerList{}, err
	}
	webURL, err := s.prowlarr.WebURL(ctx)
	if err != nil {
		return IndexerList{}, err
	}
	return IndexerList{Indexers: indexers, WebURL: webURL, LastSync: s.LastIndexerSync()}, nil
}

// UpdateIndexer replaces Magpie's settings for one indexer. Returns ErrIndexerNotFound for an unknown ID.
func (s *IndexerService) UpdateIndexer(ctx context.Context, prowlarrID int, update domain.IndexerSettings) (domain.Indexer, error) {
	if err := update.Validate(); err != nil {
		return domain.Indexer{}, err
	}
	return s.acquisition.UpdateIndexerSettings(ctx, prowlarrID, update)
}

func (s *IndexerService) IndexerOptions(ctx context.Context) (IndexerOptions, error) {
	return IndexerOptionsKey.Get(ctx, s.settings)
}

func (s *IndexerService) SetIndexerOptions(ctx context.Context, o IndexerOptions) error {
	if err := o.Validate(); err != nil {
		return err
	}
	return IndexerOptionsKey.Set(ctx, s.settings, o)
}
