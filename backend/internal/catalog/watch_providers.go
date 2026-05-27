package catalog

import (
	"context"
	"encoding/json"
	"fmt"
	"sort"
)

type WatchProvider struct {
	ProviderID int    `json:"providerId"`
	Name       string `json:"name"`
	LogoPath   string `json:"logoPath,omitempty"`
}

type WatchProviders struct {
	Region   string          `json:"region"`
	Link     *string         `json:"link,omitempty"`
	Flatrate []WatchProvider `json:"flatrate"`
}

type tmdbWatchProvidersResponse struct {
	ID      int                                    `json:"id"`
	Results map[string]tmdbWatchProvidersByRegion `json:"results"`
}

type tmdbWatchProvidersByRegion struct {
	Link     string              `json:"link"`
	Flatrate []tmdbWatchProvider `json:"flatrate"`
}

type tmdbWatchProvider struct {
	ProviderID       int    `json:"provider_id"`
	ProviderName     string `json:"provider_name"`
	LogoPath         string `json:"logo_path"`
	DisplayPriority  int    `json:"display_priority"`
}

func parseWatchProviders(payload json.RawMessage, region string) (WatchProviders, error) {
	var root tmdbWatchProvidersResponse
	if err := json.Unmarshal(payload, &root); err != nil {
		return WatchProviders{}, err
	}
	byRegion, ok := root.Results[region]
	if !ok {
		return WatchProviders{Region: region, Flatrate: []WatchProvider{}}, nil
	}

	flatrate := make([]WatchProvider, 0, len(byRegion.Flatrate))
	for _, item := range byRegion.Flatrate {
		if item.ProviderName == "" {
			continue
		}
		flatrate = append(flatrate, WatchProvider{
			ProviderID: item.ProviderID,
			Name:       item.ProviderName,
			LogoPath:   item.LogoPath,
		})
	}
	sort.Slice(flatrate, func(i, j int) bool {
		left := providerSortKey(byRegion.Flatrate, flatrate[i].ProviderID)
		right := providerSortKey(byRegion.Flatrate, flatrate[j].ProviderID)
		if left != right {
			return left < right
		}
		return flatrate[i].Name < flatrate[j].Name
	})

	result := WatchProviders{
		Region:   region,
		Flatrate: flatrate,
	}
	if byRegion.Link != "" {
		result.Link = stringPointer(byRegion.Link)
	}
	return result, nil
}

func providerSortKey(items []tmdbWatchProvider, providerID int) int {
	for _, item := range items {
		if item.ProviderID == providerID {
			return item.DisplayPriority
		}
	}
	return 0
}

func (s *Service) WatchProviders(ctx context.Context, mediaType string, tmdbID int, region string) (WatchProviders, error) {
	if mediaType != "movie" && mediaType != "tv" {
		return WatchProviders{}, fmt.Errorf("unsupported media type %q", mediaType)
	}
	if region == "" {
		return WatchProviders{}, fmt.Errorf("watch region is required")
	}
	payload, err := s.gateway.WatchProviders(ctx, mediaType, tmdbID, region)
	if err != nil {
		return WatchProviders{}, err
	}
	return parseWatchProviders(payload, region)
}
