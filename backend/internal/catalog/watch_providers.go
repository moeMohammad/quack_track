package catalog

import (
	"context"
	"encoding/json"
	"fmt"
	"sort"
	"strconv"
	"strings"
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
	ProviderID      int    `json:"provider_id"`
	ProviderName    string `json:"provider_name"`
	LogoPath        string `json:"logo_path"`
	DisplayPriority int    `json:"display_priority"`
}

var disneyPlusProviderIDs = map[int]struct{}{
	122: {},
	337: {},
	390: {},
	619: {},
}

// TMDB omits Disney+ from several Middle East region catalogs even though the
// service is available there. Supplement flatrate data from reference regions.
var disneyPlusFallbackRegions = map[string]struct{}{
	"AE": {},
	"BH": {},
	"EG": {},
	"IQ": {},
	"JO": {},
	"KW": {},
	"LB": {},
	"OM": {},
	"PS": {},
	"QA": {},
	"SA": {},
	"YE": {},
}

var disneyPlusReferenceRegions = []string{
	"US", "GB", "CA", "AU", "DE", "FR", "ES", "IT", "NL", "SG", "MY", "TH", "ID",
}

func parseWatchProviders(payload json.RawMessage, region string) (WatchProviders, error) {
	var root tmdbWatchProvidersResponse
	if err := json.Unmarshal(payload, &root); err != nil {
		return WatchProviders{}, err
	}

	byRegion, ok := root.Results[region]
	result := WatchProviders{
		Region:   region,
		Flatrate: []WatchProvider{},
	}
	if !ok {
		supplementDisneyPlusForRegion(&result, root.Results, tmdbWatchProvidersByRegion{})
		return result, nil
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
	sortFlatrateProviders(flatrate, byRegion.Flatrate)

	result.Flatrate = flatrate
	if byRegion.Link != "" {
		result.Link = stringPointer(byRegion.Link)
	}
	supplementDisneyPlusForRegion(&result, root.Results, byRegion)
	return result, nil
}

func sortFlatrateProviders(flatrate []WatchProvider, source []tmdbWatchProvider) {
	priorities := make(map[int]int, len(source))
	for _, item := range source {
		if _, exists := priorities[item.ProviderID]; !exists {
			priorities[item.ProviderID] = item.DisplayPriority
		}
	}
	sort.Slice(flatrate, func(i, j int) bool {
		left := priorities[flatrate[i].ProviderID]
		right := priorities[flatrate[j].ProviderID]
		if left != right {
			return left < right
		}
		return flatrate[i].Name < flatrate[j].Name
	})
}

func isDisneyPlusProvider(provider tmdbWatchProvider) bool {
	if _, ok := disneyPlusProviderIDs[provider.ProviderID]; ok {
		return true
	}
	return strings.Contains(strings.ToLower(provider.ProviderName), "disney")
}

func flatrateHasDisneyPlus(flatrate []WatchProvider) bool {
	for _, provider := range flatrate {
		if _, ok := disneyPlusProviderIDs[provider.ProviderID]; ok {
			return true
		}
		if strings.Contains(strings.ToLower(provider.Name), "disney") {
			return true
		}
	}
	return false
}

func findDisneyPlusProvider(results map[string]tmdbWatchProvidersByRegion) (WatchProvider, []tmdbWatchProvider, bool) {
	for _, region := range disneyPlusReferenceRegions {
		if provider, source, ok := disneyPlusProviderFromRegion(results[region]); ok {
			return provider, source, true
		}
	}
	for _, byRegion := range results {
		if provider, source, ok := disneyPlusProviderFromRegion(byRegion); ok {
			return provider, source, true
		}
	}
	return WatchProvider{}, nil, false
}

func disneyPlusProviderFromRegion(byRegion tmdbWatchProvidersByRegion) (WatchProvider, []tmdbWatchProvider, bool) {
	for _, item := range byRegion.Flatrate {
		if !isDisneyPlusProvider(item) || item.ProviderName == "" {
			continue
		}
		return WatchProvider{
			ProviderID: item.ProviderID,
			Name:       item.ProviderName,
			LogoPath:   item.LogoPath,
		}, byRegion.Flatrate, true
	}
	return WatchProvider{}, nil, false
}

func supplementDisneyPlusForRegion(result *WatchProviders, results map[string]tmdbWatchProvidersByRegion, byRegion tmdbWatchProvidersByRegion) {
	if _, ok := disneyPlusFallbackRegions[result.Region]; !ok {
		return
	}
	if flatrateHasDisneyPlus(result.Flatrate) {
		return
	}
	disneyPlus, sourceFlatrate, ok := findDisneyPlusProvider(results)
	if !ok {
		return
	}
	result.Flatrate = append(result.Flatrate, disneyPlus)
	sortFlatrateProviders(result.Flatrate, append(byRegion.Flatrate, sourceFlatrate...))
}

func (s *Service) WatchProviders(ctx context.Context, mediaType string, tmdbID int, region string) (WatchProviders, error) {
	if mediaType != "movie" && mediaType != "tv" {
		return WatchProviders{}, fmt.Errorf("unsupported media type %q", mediaType)
	}
	if region == "" {
		return WatchProviders{}, fmt.Errorf("watch region is required")
	}
	// TMDB's watch/providers response contains every region in a single payload,
	// so caching by (mediaType, tmdbID) serves all countries from one fetch.
	cacheKey := mediaType + ":" + strconv.Itoa(tmdbID)
	payload, err := s.watchCache.getOrLoad(ctx, cacheKey, watchProviderCacheTTL, func(loadCtx context.Context) (json.RawMessage, error) {
		return s.gateway.WatchProviders(loadCtx, mediaType, tmdbID, region)
	})
	if err != nil {
		return WatchProviders{}, err
	}
	return parseWatchProviders(payload, region)
}
