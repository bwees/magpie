package services

import (
	"context"
	"os"

	"magpie/internal/domain"
	"magpie/internal/repositories"
)

// Image opens the cached image, resized to the width unless it is 0.
func (s *CatalogService) Image(ctx context.Context, title domain.TitleID, kind string, width int) (*os.File, error) {
	path, err := s.catalog.ImagePath(ctx, title, kind)
	if err != nil {
		return nil, err
	}
	if path, err = repositories.Variant(path, width); err != nil {
		return nil, err
	}
	return os.Open(path)
}
