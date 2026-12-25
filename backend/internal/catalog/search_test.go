package catalog

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"testing"
)

func TestNormalizeSearchQuery(t *testing.T) {
	cases := map[string]string{
		"  Amélie!  ":   "amelie",
		"Law & Order":   "law and order",
		"Don't Look Up": "dont look up",
		"MIND  hunter":  "mind hunter",
		"...":           "",
	}
	for input, want := range cases {
		if got := normalizeSearchQuery(input); got != want {
			t.Errorf("normalizeSearchQuery(%q) = %q, want %q", input, got, want)
		}
	}
}

func TestSearchQueryVariants(t *testing.T) {
	variants := searchQueryVariants("mind hunter")
	if variants[0] != "mind hunter" {
		t.Fatalf("variants[0] = %q, want the literal query first", variants[0])
	}
	if !slices.Contains(variants, "mindhunter") {
		t.Fatalf("variants = %v, want space-collapsed form included", variants)
	}

	variants = searchQueryVariants("dr who")
	if !slices.Contains(variants, "doctor who") {
		t.Fatalf("variants = %v, want abbreviation expanded", variants)
	}

	variants = searchQueryVariants("doctor strange")
	if !slices.Contains(variants, "dr strange") {
		t.Fatalf("variants = %v, want abbreviation contracted", variants)
	}

	variants = searchQueryVariants("quiet")
	if len(variants) != 1 || variants[0] != "quiet" {
		t.Fatalf("variants = %v, want only the literal single-token query", variants)
	}

	if variants := searchQueryVariants("dr. mind hunter versus saint"); len(variants) > maxSearchVariants {
		t.Fatalf("variants = %v, want at most %d", variants, maxSearchVariants)
	}
}

func TestStringSimilarityOrdering(t *testing.T) {
	exact := stringSimilarity("mindhunter", "mindhunter")
	prefix := stringSimilarity("mindh", "mindhunter")
	fuzzy := stringSimilarity("mindhuntr", "mindhunter")
	unrelated := stringSimilarity("mindhunter", "northwind")
	if exact != 1 {
		t.Fatalf("exact similarity = %v, want 1", exact)
	}
	if prefix <= unrelated || fuzzy <= unrelated {
		t.Fatalf("similarities exact=%v prefix=%v fuzzy=%v unrelated=%v, want partial matches above unrelated", exact, prefix, fuzzy, unrelated)
	}
	if fuzzy < 0.7 {
		t.Fatalf("fuzzy similarity = %v, want near-miss to score high", fuzzy)
	}
}

func TestSearchMultiMergesVariantResults(t *testing.T) {
	gateway := &stubGateway{
		searchByQuery: map[string]json.RawMessage{
			"mind hunter": json.RawMessage(`{"page":1,"total_pages":0,"total_results":0,"results":[]}`),
			"mindhunter": json.RawMessage(`{
				"page": 1,
				"total_pages": 1,
				"total_results": 1,
				"results": [
					{
						"media_type": "tv",
						"id": 501,
						"name": "Mindhunter",
						"first_air_date": "2017-10-13",
						"vote_average": 8.2,
						"vote_count": 3000,
						"popularity": 60.5
					}
				]
			}`),
		},
	}
	service := NewService(gateway)

	response, err := service.SearchMulti(context.Background(), "mind hunter", 1)
	if err != nil {
		t.Fatalf("SearchMulti returned error: %v", err)
	}
	if len(response.Content) != 1 || response.Content[0].Title != "Mindhunter" {
		t.Fatalf("content = %#v, want Mindhunter found via variant query", response.Content)
	}
	if response.TotalElements != 1 || response.TotalPages != 1 || !response.Last {
		t.Fatalf("page metadata = %#v, want one merged result on a single page", response)
	}
	if !slices.Contains(gateway.searchQueries, "mind hunter") || !slices.Contains(gateway.searchQueries, "mindhunter") {
		t.Fatalf("gateway queries = %v, want literal and space-collapsed variants", gateway.searchQueries)
	}
}

func TestSearchMultiRanksClosestTitleFirst(t *testing.T) {
	gateway := &stubGateway{
		search: json.RawMessage(`{
			"page": 1,
			"total_pages": 1,
			"total_results": 2,
			"results": [
				{
					"media_type": "movie",
					"id": 1,
					"title": "Batman Returns",
					"release_date": "1992-06-19",
					"vote_average": 6.9,
					"vote_count": 7000,
					"popularity": 90.0
				},
				{
					"media_type": "movie",
					"id": 2,
					"title": "Batman",
					"release_date": "1989-06-23",
					"vote_average": 7.2,
					"vote_count": 8000,
					"popularity": 40.0
				}
			]
		}`),
	}
	service := NewService(gateway)

	response, err := service.SearchMulti(context.Background(), "batman", 1)
	if err != nil {
		t.Fatalf("SearchMulti returned error: %v", err)
	}
	if len(response.Content) != 2 || response.Content[0].Title != "Batman" {
		t.Fatalf("content = %#v, want exact title match ranked first", response.Content)
	}
}

func TestSearchMultiDeduplicatesAcrossVariants(t *testing.T) {
	payload := json.RawMessage(`{
		"page": 1,
		"total_pages": 1,
		"total_results": 1,
		"results": [
			{
				"media_type": "tv",
				"id": 501,
				"name": "Doctor Who",
				"first_air_date": "2005-03-26",
				"vote_average": 7.5,
				"vote_count": 3000,
				"popularity": 100.0
			}
		]
	}`)
	gateway := &stubGateway{
		searchByQuery: map[string]json.RawMessage{
			"dr who":     payload,
			"doctor who": payload,
		},
	}
	service := NewService(gateway)

	response, err := service.SearchMulti(context.Background(), "dr who", 1)
	if err != nil {
		t.Fatalf("SearchMulti returned error: %v", err)
	}
	if len(response.Content) != 1 || response.Content[0].Title != "Doctor Who" {
		t.Fatalf("content = %#v, want a single deduplicated Doctor Who result", response.Content)
	}
}

func TestSearchMultiLaterPagesPassThrough(t *testing.T) {
	gateway := &stubGateway{
		search: json.RawMessage(`{
			"page": 2,
			"total_pages": 3,
			"total_results": 50,
			"results": [
				{
					"media_type": "movie",
					"id": 9,
					"title": "Mind Games",
					"release_date": "2020-01-01"
				}
			]
		}`),
	}
	service := NewService(gateway)

	response, err := service.SearchMulti(context.Background(), "mind hunter", 2)
	if err != nil {
		t.Fatalf("SearchMulti returned error: %v", err)
	}
	if len(gateway.searchQueries) != 1 || gateway.searchQueries[0] != "mind hunter" {
		t.Fatalf("gateway queries = %v, want a single literal query for later pages", gateway.searchQueries)
	}
	if response.Page != 2 || response.TotalPages != 3 || len(response.Content) != 1 {
		t.Fatalf("response = %#v, want untouched page 2 passthrough", response)
	}
}

func TestSearchMultiKeepsEveryDirectMatch(t *testing.T) {
	page := func(firstID int, title string) json.RawMessage {
		items := make([]string, searchPageSize)
		for i := range items {
			items[i] = fmt.Sprintf(`{"media_type":"tv","id":%d,"name":%q}`, firstID+i, title)
		}
		return json.RawMessage(`{"page":1,"total_pages":5,"total_results":100,"results":[` + strings.Join(items, ",") + `]}`)
	}
	service := NewService(&stubGateway{searchByQuery: map[string]json.RawMessage{
		"dr who":     page(1, "Who Is the Dr"),
		"doctor who": page(101, "Doctor Who"),
		"drwho":      page(201, "Dr Whom"),
	}})

	response, err := service.SearchMulti(context.Background(), "dr who", 1)
	if err != nil {
		t.Fatalf("SearchMulti returned error: %v", err)
	}
	direct := 0
	for _, item := range response.Content {
		if item.ID <= searchPageSize {
			direct++
		}
	}
	if direct != searchPageSize || len(response.Content) != 2*searchPageSize {
		t.Fatalf("direct matches = %d of %d results, want %d of %d", direct, len(response.Content), searchPageSize, 2*searchPageSize)
	}
	if response.Content[0].Title != "Doctor Who" {
		t.Fatalf("first result = %q, want the closest title", response.Content[0].Title)
	}
}
