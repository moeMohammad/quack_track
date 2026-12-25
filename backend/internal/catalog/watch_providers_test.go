package catalog

import (
	"encoding/json"
	"slices"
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

func TestParseWatchProvidersDisneyPlusFallback(t *testing.T) {
	const (
		netflixJSON = `{"logo_path": "/netflix.png", "provider_id": 8, "provider_name": "Netflix", "display_priority": 0}`
		disneyJSON  = `{"logo_path": "/disney.png", "provider_id": 337, "provider_name": "Disney Plus", "display_priority": 1}`
	)
	netflix := WatchProvider{ProviderID: 8, Name: "Netflix", LogoPath: "/netflix.png"}
	disney := WatchProvider{ProviderID: 337, Name: "Disney Plus", LogoPath: "/disney.png"}

	cases := []struct {
		name    string
		region  string
		results string
		want    []WatchProvider
	}{
		{
			name:    "supplements UAE",
			region:  "AE",
			results: `{"AE": {"flatrate": [` + netflixJSON + `]}, "US": {"flatrate": [` + disneyJSON + `]}}`,
			want:    []WatchProvider{netflix, disney},
		},
		{
			name:    "supplements when UAE region is missing",
			region:  "AE",
			results: `{"US": {"flatrate": [` + disneyJSON + `]}}`,
			want:    []WatchProvider{disney},
		},
		{
			name:    "does not supplement outside fallback regions",
			region:  "DE",
			results: `{"DE": {"flatrate": [` + netflixJSON + `]}, "US": {"flatrate": [` + disneyJSON + `]}}`,
			want:    []WatchProvider{netflix},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			result, err := parseWatchProviders(json.RawMessage(`{"id": 84958, "results": `+tc.results+`}`), tc.region)
			if err != nil {
				t.Fatalf("parseWatchProviders() error = %v", err)
			}
			if !slices.Equal(result.Flatrate, tc.want) {
				t.Fatalf("flatrate = %#v, want %#v", result.Flatrate, tc.want)
			}
		})
	}
}
