package catalog

import (
	"encoding/json"
	"testing"
)

func TestParseWatchProvidersReturnsRegionFlatrate(t *testing.T) {
	payload := json.RawMessage(`{
		"id": 1396,
		"results": {
			"GB": {
				"link": "https://www.themoviedb.org/tv/1396/watch?locale=GB",
				"flatrate": [
					{
						"logo_path": "/bBC.png",
						"provider_id": 8,
						"provider_name": "Netflix",
						"display_priority": 0
					},
					{
						"logo_path": "/9.png",
						"provider_id": 3,
						"provider_name": "Amazon Prime Video",
						"display_priority": 2
					}
				]
			}
		}
	}`)

	result, err := parseWatchProviders(payload, "GB")
	if err != nil {
		t.Fatalf("parseWatchProviders() error = %v", err)
	}
	if result.Region != "GB" {
		t.Fatalf("region = %q, want GB", result.Region)
	}
	if result.Link == nil || *result.Link == "" {
		t.Fatal("link = nil, want TMDB watch link")
	}
	if len(result.Flatrate) != 2 {
		t.Fatalf("flatrate len = %d, want 2", len(result.Flatrate))
	}
	if result.Flatrate[0].Name != "Netflix" || result.Flatrate[0].LogoPath != "/bBC.png" {
		t.Fatalf("first provider = %#v, want Netflix", result.Flatrate[0])
	}
}

func TestParseWatchProvidersEmptyForUnknownRegion(t *testing.T) {
	payload := json.RawMessage(`{"id": 1, "results": {"US": {"flatrate": []}}}`)

	result, err := parseWatchProviders(payload, "GB")
	if err != nil {
		t.Fatalf("parseWatchProviders() error = %v", err)
	}
	if result.Region != "GB" || len(result.Flatrate) != 0 {
		t.Fatalf("result = %#v, want empty flatrate for GB", result)
	}
}

func TestParseWatchProvidersSupplementsDisneyPlusForUAE(t *testing.T) {
	payload := json.RawMessage(`{
		"id": 84958,
		"results": {
			"AE": {
				"link": "https://www.themoviedb.org/tv/84958-loki/watch?locale=AE",
				"flatrate": [
					{
						"logo_path": "/netflix.png",
						"provider_id": 8,
						"provider_name": "Netflix",
						"display_priority": 0
					}
				]
			},
			"US": {
				"flatrate": [
					{
						"logo_path": "/disney.png",
						"provider_id": 337,
						"provider_name": "Disney Plus",
						"display_priority": 1
					}
				]
			}
		}
	}`)

	result, err := parseWatchProviders(payload, "AE")
	if err != nil {
		t.Fatalf("parseWatchProviders() error = %v", err)
	}
	if len(result.Flatrate) != 2 {
		t.Fatalf("flatrate len = %d, want 2", len(result.Flatrate))
	}
	if result.Flatrate[0].Name != "Netflix" {
		t.Fatalf("first provider = %#v, want Netflix", result.Flatrate[0])
	}
	if result.Flatrate[1].Name != "Disney Plus" || result.Flatrate[1].ProviderID != 337 {
		t.Fatalf("second provider = %#v, want Disney Plus", result.Flatrate[1])
	}
}

func TestParseWatchProvidersSupplementsDisneyPlusWhenUAERegionMissing(t *testing.T) {
	payload := json.RawMessage(`{
		"id": 84958,
		"results": {
			"US": {
				"flatrate": [
					{
						"logo_path": "/disney.png",
						"provider_id": 337,
						"provider_name": "Disney Plus",
						"display_priority": 1
					}
				]
			}
		}
	}`)

	result, err := parseWatchProviders(payload, "AE")
	if err != nil {
		t.Fatalf("parseWatchProviders() error = %v", err)
	}
	if len(result.Flatrate) != 1 {
		t.Fatalf("flatrate len = %d, want 1", len(result.Flatrate))
	}
	if result.Flatrate[0].Name != "Disney Plus" {
		t.Fatalf("provider = %#v, want Disney Plus", result.Flatrate[0])
	}
}

func TestParseWatchProvidersDoesNotSupplementDisneyPlusOutsideFallbackRegions(t *testing.T) {
	payload := json.RawMessage(`{
		"id": 84958,
		"results": {
			"DE": {
				"flatrate": [
					{
						"logo_path": "/netflix.png",
						"provider_id": 8,
						"provider_name": "Netflix",
						"display_priority": 0
					}
				]
			},
			"US": {
				"flatrate": [
					{
						"logo_path": "/disney.png",
						"provider_id": 337,
						"provider_name": "Disney Plus",
						"display_priority": 1
					}
				]
			}
		}
	}`)

	result, err := parseWatchProviders(payload, "DE")
	if err != nil {
		t.Fatalf("parseWatchProviders() error = %v", err)
	}
	if len(result.Flatrate) != 1 || result.Flatrate[0].Name != "Netflix" {
		t.Fatalf("flatrate = %#v, want only Netflix", result.Flatrate)
	}
}
