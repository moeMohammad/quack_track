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
