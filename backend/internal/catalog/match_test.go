package catalog

import (
	"context"
	"encoding/json"
	"testing"
)

type matchGateway struct {
	Gateway
	find     string
	searches map[bool]string
	years    []*int
}

func (g *matchGateway) FindByIMDbID(context.Context, string) (json.RawMessage, error) {
	return json.RawMessage(g.find), nil
}

func (g *matchGateway) SearchTitle(_ context.Context, _ string, _ string, year *int) (json.RawMessage, error) {
	g.years = append(g.years, year)
	return json.RawMessage(g.searches[year != nil]), nil
}

func matchYear(value int) *int {
	return &value
}

func TestFindByIMDbIDResolvesMoviesAndShows(t *testing.T) {
	cases := []struct {
		name      string
		payload   string
		wantType  string
		wantID    int
		wantFound bool
	}{
		{"movie", `{"movie_results":[{"id":550}],"tv_results":[]}`, "movie", 550, true},
		{"show", `{"movie_results":[],"tv_results":[{"id":1396}]}`, "tv", 1396, true},
		{"episode only", `{"movie_results":[],"tv_results":[],"tv_episode_results":[{"id":9}]}`, "", 0, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			service := NewService(&matchGateway{find: tc.payload})

			match, found, err := service.FindByIMDbID(context.Background(), "tt0137523")

			if err != nil {
				t.Fatalf("FindByIMDbID() error = %v", err)
			}
			if found != tc.wantFound || match.MediaType != tc.wantType || match.TMDBID != tc.wantID {
				t.Fatalf("FindByIMDbID() = %+v, %v, want %s %d %v", match, found, tc.wantType, tc.wantID, tc.wantFound)
			}
		})
	}
}

func TestMatchTitle(t *testing.T) {
	cases := []struct {
		name      string
		title     string
		year      *int
		results   string
		wantID    int
		wantFound bool
	}{
		{
			name: "exact title and year", title: "Fight Club", year: matchYear(1999),
			results: `{"results":[{"id":550,"title":"Fight Club","release_date":"1999-10-15"}]}`,
			wantID:  550, wantFound: true,
		},
		{
			name: "ignores accents and punctuation", title: "Amelie", year: matchYear(2001),
			results: `{"results":[{"id":194,"title":"Amélie","release_date":"2001-04-25"}]}`,
			wantID:  194, wantFound: true,
		},
		{
			name: "matches original title", title: "Le Fabuleux Destin d'Amélie Poulain", year: matchYear(2001),
			results: `{"results":[{"id":194,"title":"Amélie","original_title":"Le Fabuleux Destin d'Amélie Poulain","release_date":"2001-04-25"}]}`,
			wantID:  194, wantFound: true,
		},
		{
			name: "allows a year's difference", title: "Dune", year: matchYear(2020),
			results: `{"results":[{"id":438631,"title":"Dune","release_date":"2021-09-15"}]}`,
			wantID:  438631, wantFound: true,
		},
		{
			name: "rejects a similar title", title: "Fight Club", year: matchYear(1999),
			results: `{"results":[{"id":1,"title":"Fight Club 2","release_date":"1999-10-15"}]}`,
		},
		{
			name: "rejects a remake from another year", title: "Dune", year: matchYear(1984),
			results: `{"results":[{"id":438631,"title":"Dune","release_date":"2021-09-15"}]}`,
		},
		{
			name: "rejects two exact matches", title: "Crash", year: matchYear(2005),
			results: `{"results":[{"id":1,"title":"Crash","release_date":"2005-05-06"},{"id":2,"title":"Crash","release_date":"2005-09-01"}]}`,
		},
		{
			name: "needs a single match without a year", title: "Crash",
			results: `{"results":[{"id":1,"title":"Crash","release_date":"2005-05-06"},{"id":2,"title":"Crash","release_date":"1996-07-04"}]}`,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			gateway := &matchGateway{searches: map[bool]string{true: tc.results, false: tc.results}}
			service := NewService(gateway)

			id, found, err := service.MatchTitle(context.Background(), "movie", tc.title, tc.year)

			if err != nil {
				t.Fatalf("MatchTitle() error = %v", err)
			}
			if id != tc.wantID || found != tc.wantFound {
				t.Fatalf("MatchTitle() = %d, %v, want %d, %v", id, found, tc.wantID, tc.wantFound)
			}
		})
	}
}

func TestMatchTitleRetriesWithoutTheYearFilter(t *testing.T) {
	gateway := &matchGateway{searches: map[bool]string{
		true:  `{"results":[]}`,
		false: `{"results":[{"id":7,"title":"Sleeper Hit","release_date":"2010-01-01"}]}`,
	}}
	service := NewService(gateway)

	id, found, err := service.MatchTitle(context.Background(), "movie", "Sleeper Hit", matchYear(2009))

	if err != nil || !found || id != 7 {
		t.Fatalf("MatchTitle() = %d, %v, %v, want 7, true, nil", id, found, err)
	}
	if len(gateway.years) != 2 {
		t.Fatalf("searches = %d, want 2", len(gateway.years))
	}
}

func TestMatchTitleMatchesShows(t *testing.T) {
	gateway := &matchGateway{searches: map[bool]string{
		true: `{"results":[{"id":1396,"name":"Breaking Bad","first_air_date":"2008-01-20"}]}`,
	}}
	service := NewService(gateway)

	id, found, err := service.MatchTitle(context.Background(), "tv", "Breaking Bad", matchYear(2008))

	if err != nil || !found || id != 1396 {
		t.Fatalf("MatchTitle() = %d, %v, %v, want 1396, true, nil", id, found, err)
	}
}
