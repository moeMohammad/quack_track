package recommendations

import (
	"context"

	"quacktrack/backend/internal/catalog"
)

type CatalogCandidateCatalog interface {
	GenreID(context.Context, string, string) (int, bool, error)
	Discover(context.Context, string, string, *int, *int, int) (catalog.PagedResponse[catalog.MediaSummary], error)
}

type CatalogCandidateProvider struct {
	catalog CatalogCandidateCatalog
}

func NewCatalogCandidateProvider(catalogService CatalogCandidateCatalog) *CatalogCandidateProvider {
	return &CatalogCandidateProvider{catalog: catalogService}
}

func (p *CatalogCandidateProvider) Discover(ctx context.Context, mediaType string, genreName string) ([]CandidateItem, error) {
	genreID, ok, err := p.catalog.GenreID(ctx, mediaType, genreName)
	if err != nil {
		return nil, err
	}
	if !ok {
		return []CandidateItem{}, nil
	}
	page, err := p.catalog.Discover(ctx, mediaType, "popularity.desc", &genreID, nil, 1)
	if err != nil {
		return nil, err
	}
	return mapCandidateItems(mediaType, page), nil
}

func (p *CatalogCandidateProvider) DiscoverPopular(ctx context.Context, mediaType string) ([]CandidateItem, error) {
	page, err := p.catalog.Discover(ctx, mediaType, "popularity.desc", nil, nil, 1)
	if err != nil {
		return nil, err
	}
	return mapCandidateItems(mediaType, page), nil
}

func mapCandidateItems(mediaType string, page catalog.PagedResponse[catalog.MediaSummary]) []CandidateItem {
	items := make([]CandidateItem, 0, len(page.Content))
	for _, item := range page.Content {
		itemMediaType := item.MediaType
		if itemMediaType == "" {
			itemMediaType = mediaType
		}
		if !allowedMediaTypes[itemMediaType] || item.ID <= 0 {
			continue
		}
		items = append(items, CandidateItem{
			MediaType:         itemMediaType,
			TMDBID:            int64(item.ID),
			Title:             item.Title,
			ReleaseYear:       item.ReleaseYear,
			PosterPath:        item.PosterPath,
			BackdropPath:      item.BackdropPath,
			GenreNames:        nonNilStrings(item.GenreNames),
			Rating10:          item.Rating10,
			CommunityScore100: item.CommunityScore100,
			VoteCount:         item.VoteCount,
		})
	}
	return items
}
