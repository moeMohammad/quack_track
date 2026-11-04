package catalog

import (
	"context"
	"encoding/json"
	"strconv"
	"strings"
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
	payload, err := s.gateway.FindByIMDbID(ctx, imdbID)
	if err != nil {
		return ExternalMatch{}, false, err
	}
	var results tmdbFindResults
	if err := json.Unmarshal(payload, &results); err != nil {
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

// MatchTitle finds the one title that matches a name and year exactly. It
// reports no match rather than guessing, because a wrong match would silently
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
	payload, err := s.gateway.SearchTitle(ctx, mediaType, title, searchYear)
	if err != nil {
		return nil, err
	}
	var response struct {
		Results []tmdbTitleResult `json:"results"`
	}
	if err := json.Unmarshal(payload, &response); err != nil {
		return nil, err
	}
	want := comparableTitle(title)
	matches := []int{}
	for _, result := range response.Results {
		names := []string{result.Title, result.OriginalTitle, result.Name, result.OriginalName}
		if !anyTitleMatches(names, want) {
			continue
		}
		if wantYear != nil && !yearIsClose(result.firstReleased(), *wantYear) {
			continue
		}
		matches = append(matches, result.ID)
	}
	return matches, nil
}

func anyTitleMatches(names []string, want string) bool {
	for _, name := range names {
		if name != "" && comparableTitle(name) == want {
			return true
		}
	}
	return false
}

func (r tmdbTitleResult) firstReleased() string {
	if r.ReleaseDate != "" {
		return r.ReleaseDate
	}
	return r.FirstAirDate
}

func yearIsClose(date string, want int) bool {
	if len(date) < 4 {
		return false
	}
	year, err := strconv.Atoi(date[:4])
	if err != nil {
		return false
	}
	difference := year - want
	return difference >= -1 && difference <= 1
}

// comparableTitle ignores case, accents, and punctuation, so "Amélie" matches
// "Amelie" and "Spider-Man" matches "Spider Man".
func comparableTitle(title string) string {
	folded := strings.ReplaceAll(normalizeSearchQuery(title), "&", " and ")
	fields := strings.FieldsFunc(folded, func(character rune) bool {
		return !isTitleCharacter(character)
	})
	return strings.Join(fields, " ")
}

func isTitleCharacter(character rune) bool {
	return character >= '0' && character <= '9' || character >= 'a' && character <= 'z' || character > 127
}
