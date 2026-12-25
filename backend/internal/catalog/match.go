package catalog

import (
	"context"
	"slices"
)

// ExternalMatch identifies a TMDB title found from another service's ID.
type ExternalMatch struct {
	MediaType string
	TMDBID    int
}

type tmdbFindResults struct {
	MovieResults []struct {
		ID int `json:"id"`
	} `json:"movie_results"`
	TVResults []struct {
		ID int `json:"id"`
	} `json:"tv_results"`
}

type tmdbTitleResult struct {
	ID            int    `json:"id"`
	Title         string `json:"title"`
	OriginalTitle string `json:"original_title"`
	ReleaseDate   string `json:"release_date"`
	Name          string `json:"name"`
	OriginalName  string `json:"original_name"`
	FirstAirDate  string `json:"first_air_date"`
}

// FindByIMDbID resolves an IMDb title ID. Episodes and people are not library
// items, so they report no match.
func (s *Service) FindByIMDbID(ctx context.Context, imdbID string) (ExternalMatch, bool, error) {
	results, err := decodeJSON[tmdbFindResults](s.gateway.FindByIMDbID(ctx, imdbID))
	if err != nil {
		return ExternalMatch{}, false, err
	}
	if len(results.MovieResults) > 0 {
		return ExternalMatch{MediaType: "movie", TMDBID: results.MovieResults[0].ID}, true, nil
	}
	if len(results.TVResults) > 0 {
		return ExternalMatch{MediaType: "tv", TMDBID: results.TVResults[0].ID}, true, nil
	}
	return ExternalMatch{}, false, nil
}

// MatchTitle finds the one title that matches a name exactly and a year within
// one. It reports no match rather than guessing, because a wrong match would silently
// put the wrong title in someone's history.
func (s *Service) MatchTitle(ctx context.Context, mediaType string, title string, year *int) (int, bool, error) {
	if err := validateMediaType(mediaType); err != nil {
		return 0, false, err
	}
	matches, err := s.searchExactTitle(ctx, mediaType, title, year, year)
	if err != nil || len(matches) > 0 || year == nil {
		return singleMatch(matches), len(matches) == 1, err
	}
	// The year filter uses TMDB's release date, which can sit a year away from
	// the year other services show for the same title.
	matches, err = s.searchExactTitle(ctx, mediaType, title, nil, year)
	return singleMatch(matches), len(matches) == 1, err
}

func singleMatch(matches []int) int {
	if len(matches) == 1 {
		return matches[0]
	}
	return 0
}

func (s *Service) searchExactTitle(ctx context.Context, mediaType string, title string, searchYear *int, wantYear *int) ([]int, error) {
	response, err := decodeJSON[tmdbPage[tmdbTitleResult]](s.gateway.SearchTitle(ctx, mediaType, title, searchYear))
	if err != nil {
		return nil, err
	}
	// Normalizing ignores case, accents, and punctuation, so "Amélie" matches
	// "Amelie" and "Spider-Man" matches "Spider Man".
	want := normalizeSearchQuery(title)
	matches := []int{}
	for _, result := range response.Results {
		names := []string{result.Title, result.OriginalTitle, result.Name, result.OriginalName}
		if !slices.ContainsFunc(names, func(name string) bool { return name != "" && normalizeSearchQuery(name) == want }) {
			continue
		}
		if wantYear != nil && !yearIsClose(result.firstReleased(), *wantYear) {
			continue
		}
		matches = append(matches, result.ID)
	}
	return matches, nil
}

func (r tmdbTitleResult) firstReleased() string {
	if r.ReleaseDate != "" {
		return r.ReleaseDate
	}
	return r.FirstAirDate
}

func yearIsClose(date string, want int) bool {
	year := yearFromDate(date)
	return year != nil && *year >= want-1 && *year <= want+1
}
