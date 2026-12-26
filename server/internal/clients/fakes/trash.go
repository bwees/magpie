package fakes

import (
	"context"
	"slices"
	"sync"

	"magpie/internal/clients"
	"magpie/internal/domain"
	"magpie/internal/utils/scripted"
)

const (
	TrashGuidesCustomFormats   scripted.Method = "TrashGuides.CustomFormats"
	TrashGuidesQualityProfiles scripted.Method = "TrashGuides.QualityProfiles"
	TrashGuidesQualitySizes    scripted.Method = "TrashGuides.QualitySizes"
)

type trashGuide struct {
	formats  []clients.TrashCustomFormat
	profiles []domain.TrashQualityProfile
	sizes    []clients.TrashQualitySize
}

// TrashGuides serves the guide data set per app. An app with nothing set returns empty lists.
type TrashGuides struct {
	scripted.Script

	mu     sync.RWMutex
	guides map[domain.TrashApp]trashGuide
}

var _ clients.TrashGuides = (*TrashGuides)(nil)

func NewTrashGuides() *TrashGuides {
	return &TrashGuides{guides: map[domain.TrashApp]trashGuide{}}
}

func (g *TrashGuides) SetCustomFormats(app domain.TrashApp, formats ...clients.TrashCustomFormat) {
	g.update(app, func(guide *trashGuide) { guide.formats = formats })
}

func (g *TrashGuides) SetQualityProfiles(app domain.TrashApp, profiles ...domain.TrashQualityProfile) {
	g.update(app, func(guide *trashGuide) { guide.profiles = profiles })
}

func (g *TrashGuides) SetQualitySizes(app domain.TrashApp, sizes ...clients.TrashQualitySize) {
	g.update(app, func(guide *trashGuide) { guide.sizes = sizes })
}

func (g *TrashGuides) CustomFormats(ctx context.Context, app domain.TrashApp) ([]clients.TrashCustomFormat, error) {
	if err := g.Enter(ctx, TrashGuidesCustomFormats); err != nil {
		return nil, err
	}
	return slices.Clone(g.guide(app).formats), nil
}

func (g *TrashGuides) QualityProfiles(ctx context.Context, app domain.TrashApp) ([]domain.TrashQualityProfile, error) {
	if err := g.Enter(ctx, TrashGuidesQualityProfiles); err != nil {
		return nil, err
	}
	return slices.Clone(g.guide(app).profiles), nil
}

func (g *TrashGuides) QualitySizes(ctx context.Context, app domain.TrashApp) ([]clients.TrashQualitySize, error) {
	if err := g.Enter(ctx, TrashGuidesQualitySizes); err != nil {
		return nil, err
	}
	return slices.Clone(g.guide(app).sizes), nil
}

func (g *TrashGuides) guide(app domain.TrashApp) trashGuide {
	g.mu.RLock()
	defer g.mu.RUnlock()
	return g.guides[app]
}

func (g *TrashGuides) update(app domain.TrashApp, fn func(*trashGuide)) {
	g.mu.Lock()
	defer g.mu.Unlock()
	guide := g.guides[app]
	fn(&guide)
	g.guides[app] = guide
}
