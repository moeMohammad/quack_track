package httpapi

import (
	"context"
	"net/http"
	"quacktrack/backend/internal/catalog"
)

type CatalogApp interface {
	SearchMulti(context.Context, string, int) (catalog.PagedResponse[catalog.SearchResult], error)
	Trending(context.Context, string, string, int) (catalog.PagedResponse[catalog.MediaSummary], error)
	Discover(context.Context, string, string, *int, *int, int) (catalog.PagedResponse[catalog.MediaSummary], error)
	MediaDetail(context.Context, string, int) (catalog.MediaDetail, error)
	WatchProviders(context.Context, string, int, string) (catalog.WatchProviders, error)
	SpecialsDetail(context.Context, int) (catalog.MediaDetail, error)
	SeasonEpisodes(context.Context, string, int, int) ([]catalog.SeasonEpisode, error)
	SeasonEpisode(context.Context, string, int, int, int) (catalog.EpisodeDetail, error)
	PersonDetail(context.Context, int) (catalog.PersonDetail, error)
}

func (s *Server) handleSearchMulti(w http.ResponseWriter, r *http.Request) {
	page := queryInt(r, "page", 1)
	response, err := s.requireCatalog().SearchMulti(r.Context(), r.URL.Query().Get("q"), page)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, response)
}

func (s *Server) handleTrending(w http.ResponseWriter, r *http.Request) {
	mediaType := queryString(r, "type", "all")
	if mediaType == "all" {
		mediaType = "movie"
	}
	response, err := s.requireCatalog().Trending(r.Context(), mediaType, queryString(r, "window", "week"), queryInt(r, "page", 1))
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, response)
}

func (s *Server) handleDiscover(w http.ResponseWriter, r *http.Request) {
	response, err := s.requireCatalog().Discover(
		r.Context(),
		r.URL.Query().Get("type"),
		queryString(r, "sort", "popularity.desc"),
		queryOptionalInt(r, "genre"),
		queryOptionalInt(r, "year"),
		queryInt(r, "page", 1),
	)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, response)
}

func (s *Server) handleMediaDetail(w http.ResponseWriter, r *http.Request) {
	tmdbID, ok := pathInt(w, r, "tmdbID")
	if !ok {
		return
	}
	response, err := s.requireCatalog().MediaDetail(r.Context(), r.PathValue("mediaType"), tmdbID)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, response)
}

func (s *Server) handleWatchProviders(w http.ResponseWriter, r *http.Request) {
	tmdbID, ok := pathInt(w, r, "tmdbID")
	if !ok {
		return
	}
	mediaType := r.PathValue("mediaType")
	if mediaType != "movie" && mediaType != "tv" {
		writeError(w, NewHTTPError(http.StatusBadRequest, "mediaType must be movie or tv"))
		return
	}
	response, err := s.requireCatalog().WatchProviders(r.Context(), mediaType, tmdbID, s.watchRegion(r))
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, response)
}

func (s *Server) handleSpecialsDetail(w http.ResponseWriter, r *http.Request) {
	tmdbID, ok := pathInt(w, r, "tmdbID")
	if !ok {
		return
	}
	response, err := s.requireCatalog().SpecialsDetail(r.Context(), tmdbID)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, response)
}

func (s *Server) handleSeasonEpisodes(w http.ResponseWriter, r *http.Request) {
	tmdbID, ok := pathInt(w, r, "tmdbID")
	if !ok {
		return
	}
	response, err := s.requireCatalog().SeasonEpisodes(r.Context(), r.PathValue("mediaType"), tmdbID, queryInt(r, "season", 0))
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, response)
}

func (s *Server) handleSeasonEpisode(w http.ResponseWriter, r *http.Request) {
	tmdbID, ok := pathInt(w, r, "tmdbID")
	if !ok {
		return
	}
	seasonNumber, ok := pathInt(w, r, "seasonNumber")
	if !ok {
		return
	}
	episodeNumber, ok := pathInt(w, r, "episodeNumber")
	if !ok {
		return
	}
	response, err := s.requireCatalog().SeasonEpisode(r.Context(), r.PathValue("mediaType"), tmdbID, seasonNumber, episodeNumber)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, response)
}

func (s *Server) handlePersonDetail(w http.ResponseWriter, r *http.Request) {
	personID, ok := pathInt(w, r, "personID")
	if !ok {
		return
	}
	response, err := s.requireCatalog().PersonDetail(r.Context(), personID)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, response)
}
