package catalog

import (
	"compress/gzip"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

type APIError struct {
	StatusCode int
	Message    string
}

func (e APIError) Error() string {
	return fmt.Sprintf("TMDB request failed (%d): %s", e.StatusCode, e.Message)
}

func (e APIError) HTTPStatus() int {
	if e.StatusCode == http.StatusNotFound {
		return http.StatusNotFound
	}
	if e.StatusCode >= 400 && e.StatusCode < 500 {
		return http.StatusBadRequest
	}
	return http.StatusBadGateway
}

func (e APIError) HTTPMessage() string {
	if e.StatusCode == http.StatusNotFound {
		return "Catalog resource not found"
	}
	return e.Message
}

type NotFoundError struct {
	Resource string
}

func (e NotFoundError) Error() string {
	return e.Resource + " not found"
}

func (e NotFoundError) HTTPStatus() int {
	return http.StatusNotFound
}

func (e NotFoundError) HTTPMessage() string {
	return e.Resource + " not found"
}

type TMDBClientConfig struct {
	BaseURL         string
	ReadAccessToken string
	Language        string
}

type TMDBClient struct {
	config TMDBClientConfig
	client *http.Client
}

func NewTMDBClient(config TMDBClientConfig, client *http.Client) *TMDBClient {
	if config.BaseURL == "" {
		config.BaseURL = "https://api.themoviedb.org/3"
	}
	if config.Language == "" {
		config.Language = "en-US"
	}
	if client == nil {
		transport := http.DefaultTransport.(*http.Transport).Clone()
		transport.DisableCompression = true
		transport.MaxIdleConnsPerHost = 32
		client = &http.Client{
			Timeout:   10 * time.Second,
			Transport: transport,
		}
	}
	config.BaseURL = strings.TrimRight(config.BaseURL, "/")
	return &TMDBClient{config: config, client: client}
}

func (c *TMDBClient) SearchMulti(ctx context.Context, query string, page int) (json.RawMessage, error) {
	values := c.baseParams(page)
	values.Set("query", query)
	return c.get(ctx, "/search/multi", values)
}

func (c *TMDBClient) Trending(ctx context.Context, mediaType string, window string, page int) (json.RawMessage, error) {
	return c.get(ctx, "/trending/"+mediaType+"/"+window, c.baseParams(page))
}

// topRatedMinVoteCount keeps rating sorts meaningful: without a floor, TMDB
// ranks a single 10/10 vote above a million-vote 9, so obscure and unreleased
// titles dominate. Matches the threshold TMDB uses for its own Top Rated chart.
const topRatedMinVoteCount = 200

func (c *TMDBClient) Discover(ctx context.Context, mediaType string, sort string, genre *int, year *int, page int) (json.RawMessage, error) {
	values := c.baseParams(page)
	if sort == "" {
		sort = "popularity.desc"
	}
	values.Set("sort_by", sort)
	releaseDateKey := "first_air_date"
	if mediaType == "movie" {
		releaseDateKey = "primary_release_date"
	}
	today := time.Now().UTC().Format("2006-01-02")
	switch {
	case strings.HasPrefix(sort, "vote_average."):
		values.Set("vote_count.gte", strconv.Itoa(topRatedMinVoteCount))
		values.Set(releaseDateKey+".lte", today)
	case sort == "primary_release_date.desc" || sort == "first_air_date.desc":
		values.Set(releaseDateKey+".lte", today)
	}
	if genre != nil {
		values.Set("with_genres", strconv.Itoa(*genre))
	}
	if year != nil {
		key := "first_air_date_year"
		if mediaType == "movie" {
			key = "primary_release_year"
		}
		values.Set(key, strconv.Itoa(*year))
	}
	return c.get(ctx, "/discover/"+mediaType, values)
}

func (c *TMDBClient) Genres(ctx context.Context, mediaType string) (json.RawMessage, error) {
	return c.get(ctx, "/genre/"+mediaType+"/list", c.baseParams(0))
}

func (c *TMDBClient) MediaDetail(ctx context.Context, mediaType string, tmdbID int) (json.RawMessage, error) {
	values := c.baseParams(0)
	if mediaType == "movie" {
		values.Set("append_to_response", "credits,keywords,release_dates")
		return c.get(ctx, "/movie/"+strconv.Itoa(tmdbID), values)
	}
	values.Set("append_to_response", "credits,keywords,content_ratings")
	return c.get(ctx, "/tv/"+strconv.Itoa(tmdbID), values)
}

// BasicMediaDetail fetches core movie/TV fields (status, seasons, release_date,
// next_episode_to_air) without the large credits/keywords/ratings sub-payloads.
func (c *TMDBClient) BasicMediaDetail(ctx context.Context, mediaType string, tmdbID int) (json.RawMessage, error) {
	values := c.baseParams(0)
	if mediaType == "movie" {
		return c.get(ctx, "/movie/"+strconv.Itoa(tmdbID), values)
	}
	return c.get(ctx, "/tv/"+strconv.Itoa(tmdbID), values)
}

func (c *TMDBClient) CollectionDetail(ctx context.Context, collectionID int) (json.RawMessage, error) {
	return c.get(ctx, "/collection/"+strconv.Itoa(collectionID), c.baseParams(0))
}

func (c *TMDBClient) SeasonDetail(ctx context.Context, tmdbID int, seasonNumber int) (json.RawMessage, error) {
	return c.get(ctx, "/tv/"+strconv.Itoa(tmdbID)+"/season/"+strconv.Itoa(seasonNumber), c.baseParams(0))
}

func (c *TMDBClient) PersonDetail(ctx context.Context, personID int) (json.RawMessage, error) {
	values := c.baseParams(0)
	values.Set("append_to_response", "combined_credits")
	return c.get(ctx, "/person/"+strconv.Itoa(personID), values)
}

func (c *TMDBClient) WatchProviders(ctx context.Context, mediaType string, tmdbID int, watchRegion string) (json.RawMessage, error) {
	values := c.baseParams(0)
	values.Set("watch_region", watchRegion)
	path := "/tv/" + strconv.Itoa(tmdbID) + "/watch/providers"
	if mediaType == "movie" {
		path = "/movie/" + strconv.Itoa(tmdbID) + "/watch/providers"
	}
	return c.get(ctx, path, values)
}

func (c *TMDBClient) FindByIMDbID(ctx context.Context, imdbID string) (json.RawMessage, error) {
	values := c.baseParams(1)
	values.Set("external_source", "imdb_id")
	return c.get(ctx, "/find/"+url.PathEscape(imdbID), values)
}

func (c *TMDBClient) SearchTitle(ctx context.Context, mediaType string, title string, year *int) (json.RawMessage, error) {
	values := c.baseParams(1)
	values.Set("query", title)
	if year != nil {
		if mediaType == "tv" {
			values.Set("first_air_date_year", strconv.Itoa(*year))
		} else {
			values.Set("year", strconv.Itoa(*year))
		}
	}
	return c.get(ctx, "/search/"+mediaType, values)
}

func (c *TMDBClient) get(ctx context.Context, path string, values url.Values) (json.RawMessage, error) {
	if c.config.ReadAccessToken == "" {
		return nil, fmt.Errorf("TMDB read access token is not configured")
	}
	requestURL := c.config.BaseURL + path
	if encoded := values.Encode(); encoded != "" {
		requestURL += "?" + encoded
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, requestURL, nil)
	if err != nil {
		return nil, err
	}
	request.Header.Set("Authorization", "Bearer "+c.config.ReadAccessToken)
	request.Header.Set("Accept", "application/json")

	response, err := c.client.Do(request)
	if err != nil {
		return nil, err
	}
	defer response.Body.Close()
	body, err := readResponseBody(response)
	if err != nil {
		return nil, err
	}
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		return nil, APIError{StatusCode: response.StatusCode, Message: response.Status}
	}
	return json.RawMessage(body), nil
}

func readResponseBody(response *http.Response) ([]byte, error) {
	reader := io.Reader(response.Body)
	if strings.EqualFold(strings.TrimSpace(response.Header.Get("Content-Encoding")), "gzip") {
		gzipReader, err := gzip.NewReader(response.Body)
		if err != nil {
			return nil, err
		}
		defer gzipReader.Close()
		reader = gzipReader
	}
	return io.ReadAll(reader)
}

func (c *TMDBClient) baseParams(page int) url.Values {
	values := url.Values{}
	values.Set("language", c.config.Language)
	if page > 0 {
		values.Set("page", strconv.Itoa(page))
	}
	return values
}
