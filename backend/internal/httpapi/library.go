package httpapi

import (
	"context"
	"net/http"
	"quacktrack/backend/internal/library"
)

type LibraryApp interface {
	GetItem(context.Context, string, string, int64, string) (library.ItemResponse, error)
	ListFollowingStatusesForMedia(context.Context, string, string, int64, string) ([]library.FollowingStatusResponse, error)
	UpsertItem(context.Context, string, string, int64, string, library.UpsertItemRequest) (library.ItemResponse, error)
	DeleteItem(context.Context, string, string, int64, string) error
	ToggleFavorite(context.Context, string, string, int64, string) (library.FavoriteResponse, error)
	LogMovieRewatch(context.Context, string, string, int64) (library.RewatchPassResponse, error)
	AiringSoon(context.Context, string) ([]library.AiringSoonResponse, error)
	ImportBatch(context.Context, string, library.ImportRequest) (library.ImportResponse, error)
	ListForUser(context.Context, string, string, string) ([]library.LibraryItemDetailResponse, error)
	CountsForUser(context.Context, string, string) (library.LibraryStatusCountsResponse, error)
	PageForUser(context.Context, string, string, string, string, string, int, int) (library.PagedResponse[library.LibraryItemDetailResponse], error)
	GetEpisodeProgress(context.Context, string, string, int64, int, string) (library.EpisodeProgressResponse, error)
	SetEpisodeWatched(context.Context, string, string, int64, int, int, string, library.EpisodeProgressRequest) (library.EpisodeProgressEntry, error)
	SetEpisodeWatchedBatch(context.Context, string, string, int64, int, string, library.EpisodeProgressBatchRequest) (library.EpisodeProgressBatchResponse, error)
	GetSeasonEntry(context.Context, string, string, int64, int, string) (library.SeasonEntryResponse, error)
	UpsertSeasonEntry(context.Context, string, string, int64, int, string, library.SeasonEntryRequest) (library.SeasonEntryResponse, error)
	PeekNextEpisode(context.Context, string, string, int64, string) (library.NextEpisodeInfoResponse, error)
	MarkNextEpisode(context.Context, string, string, int64, string) (library.EpisodeProgressEntry, bool, error)
	GetSeasonRewatch(context.Context, string, string, int64, int, string) (library.RewatchProgressResponse, error)
	StartSeasonRewatch(context.Context, string, string, int64, int, string) (library.RewatchProgressResponse, error)
	SetRewatchEpisodeWatched(context.Context, string, string, int64, int, int, string, library.EpisodeProgressRequest) (library.RewatchEpisodeProgressEntry, error)
	SetRewatchEpisodeWatchedBatch(context.Context, string, string, int64, int, string, library.EpisodeProgressBatchRequest) (library.RewatchEpisodeProgressBatchResponse, error)
}

func (s *Server) handleUserLibraryList(w http.ResponseWriter, r *http.Request) {
	user, ok := s.publicUser(w, r)
	if !ok {
		return
	}
	q := r.URL.Query()
	if q.Get("inProgress") == "true" {
		if inProgressApp, ok := s.requireLibrary().(interface {
			ListInProgressForUser(context.Context, string) ([]library.LibraryItemDetailResponse, error)
		}); ok {
			response, err := inProgressApp.ListInProgressForUser(r.Context(), user.ID)
			if err != nil {
				writeError(w, err)
				return
			}
			writeJSON(w, http.StatusOK, response)
			return
		}
	}
	response, err := s.requireLibrary().ListForUser(
		r.Context(),
		user.ID,
		q.Get("mediaType"),
		q.Get("status"),
	)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, response)
}

func (s *Server) handleUserLibraryCounts(w http.ResponseWriter, r *http.Request) {
	user, ok := s.publicUser(w, r)
	if !ok {
		return
	}
	response, err := s.requireLibrary().CountsForUser(
		r.Context(),
		user.ID,
		r.URL.Query().Get("mediaType"),
	)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, response)
}

func (s *Server) handleUserLibraryPage(w http.ResponseWriter, r *http.Request) {
	user, ok := s.publicUser(w, r)
	if !ok {
		return
	}
	response, err := s.requireLibrary().PageForUser(
		r.Context(),
		user.ID,
		r.URL.Query().Get("mediaType"),
		r.URL.Query().Get("status"),
		queryString(r, "sort", "default"),
		queryString(r, "direction", "desc"),
		queryInt(r, "page", 0),
		queryInt(r, "size", 50),
	)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, response)
}

func (s *Server) handleLibraryAiringSoon(w http.ResponseWriter, r *http.Request) {
	user, ok := s.requireAuthenticatedUser(w, r)
	if !ok {
		return
	}
	response, err := s.requireLibrary().AiringSoon(r.Context(), user.ID)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, response)
}

func (s *Server) handleLibraryGetItem(w http.ResponseWriter, r *http.Request) {
	user, ok := s.requireAuthenticatedUser(w, r)
	if !ok {
		return
	}
	tmdbID, ok := pathInt(w, r, "tmdbID")
	if !ok {
		return
	}
	response, err := s.requireLibrary().GetItem(r.Context(), user.ID, r.PathValue("mediaType"), int64(tmdbID), queryString(r, "variant", "main"))
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, response)
}

func (s *Server) handleLibraryFollowingStatuses(w http.ResponseWriter, r *http.Request) {
	user, ok := s.requireAuthenticatedUser(w, r)
	if !ok {
		return
	}
	tmdbID, ok := pathInt(w, r, "tmdbID")
	if !ok {
		return
	}
	response, err := s.requireLibrary().ListFollowingStatusesForMedia(
		r.Context(),
		user.ID,
		r.PathValue("mediaType"),
		int64(tmdbID),
		queryString(r, "variant", "main"),
	)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, response)
}

func (s *Server) handleLibraryUpsertItem(w http.ResponseWriter, r *http.Request) {
	user, ok := s.requireAuthenticatedUser(w, r)
	if !ok {
		return
	}
	tmdbID, ok := pathInt(w, r, "tmdbID")
	if !ok {
		return
	}
	var request library.UpsertItemRequest
	if !decodeJSON(w, r, &request) {
		return
	}
	response, err := s.requireLibrary().UpsertItem(r.Context(), user.ID, r.PathValue("mediaType"), int64(tmdbID), queryString(r, "variant", "main"), request)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, response)
}

func (s *Server) handleLibraryDeleteItem(w http.ResponseWriter, r *http.Request) {
	user, ok := s.requireAuthenticatedUser(w, r)
	if !ok {
		return
	}
	tmdbID, ok := pathInt(w, r, "tmdbID")
	if !ok {
		return
	}
	if err := s.requireLibrary().DeleteItem(r.Context(), user.ID, r.PathValue("mediaType"), int64(tmdbID), queryString(r, "variant", "main")); err != nil {
		writeError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) handleLibraryToggleFavorite(w http.ResponseWriter, r *http.Request) {
	user, ok := s.requireAuthenticatedUser(w, r)
	if !ok {
		return
	}
	tmdbID, ok := pathInt(w, r, "tmdbID")
	if !ok {
		return
	}
	response, err := s.requireLibrary().ToggleFavorite(r.Context(), user.ID, r.PathValue("mediaType"), int64(tmdbID), queryString(r, "variant", "main"))
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, response)
}

func (s *Server) handleLibraryLogMovieRewatch(w http.ResponseWriter, r *http.Request) {
	user, ok := s.requireAuthenticatedUser(w, r)
	if !ok {
		return
	}
	tmdbID, ok := pathInt(w, r, "tmdbID")
	if !ok {
		return
	}
	response, err := s.requireLibrary().LogMovieRewatch(
		r.Context(),
		user.ID,
		r.PathValue("mediaType"),
		int64(tmdbID),
	)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, response)
}

func (s *Server) handleLibraryPeekNextEpisode(w http.ResponseWriter, r *http.Request) {
	user, ok := s.requireAuthenticatedUser(w, r)
	if !ok {
		return
	}
	tmdbID, ok := pathInt(w, r, "tmdbID")
	if !ok {
		return
	}
	response, err := s.requireLibrary().PeekNextEpisode(
		r.Context(),
		user.ID,
		r.PathValue("mediaType"),
		int64(tmdbID),
		queryString(r, "variant", "main"),
	)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, response)
}

func (s *Server) handleLibraryMarkNextEpisode(w http.ResponseWriter, r *http.Request) {
	user, ok := s.requireAuthenticatedUser(w, r)
	if !ok {
		return
	}
	tmdbID, ok := pathInt(w, r, "tmdbID")
	if !ok {
		return
	}
	response, marked, err := s.requireLibrary().MarkNextEpisode(
		r.Context(),
		user.ID,
		r.PathValue("mediaType"),
		int64(tmdbID),
		queryString(r, "variant", "main"),
	)
	if err != nil {
		writeError(w, err)
		return
	}
	if !marked {
		w.WriteHeader(http.StatusNoContent)
		return
	}
	writeJSON(w, http.StatusOK, response)
}

func (s *Server) handleLibraryGetEpisodeProgress(w http.ResponseWriter, r *http.Request) {
	user, ok := s.requireAuthenticatedUser(w, r)
	if !ok {
		return
	}
	tmdbID, ok := pathInt(w, r, "tmdbID")
	if !ok {
		return
	}
	response, err := s.requireLibrary().GetEpisodeProgress(
		r.Context(),
		user.ID,
		r.PathValue("mediaType"),
		int64(tmdbID),
		queryInt(r, "season", 0),
		queryString(r, "variant", "main"),
	)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, response)
}

func (s *Server) handleLibrarySetEpisodeWatched(w http.ResponseWriter, r *http.Request) {
	user, ok := s.requireAuthenticatedUser(w, r)
	if !ok {
		return
	}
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
	var request library.EpisodeProgressRequest
	if !decodeJSON(w, r, &request) {
		return
	}
	response, err := s.requireLibrary().SetEpisodeWatched(
		r.Context(),
		user.ID,
		r.PathValue("mediaType"),
		int64(tmdbID),
		seasonNumber,
		episodeNumber,
		queryString(r, "variant", "main"),
		request,
	)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, response)
}

func (s *Server) handleLibrarySetEpisodeWatchedBatch(w http.ResponseWriter, r *http.Request) {
	user, ok := s.requireAuthenticatedUser(w, r)
	if !ok {
		return
	}
	tmdbID, ok := pathInt(w, r, "tmdbID")
	if !ok {
		return
	}
	seasonNumber, ok := pathInt(w, r, "seasonNumber")
	if !ok {
		return
	}
	var request library.EpisodeProgressBatchRequest
	if !decodeJSON(w, r, &request) {
		return
	}
	response, err := s.requireLibrary().SetEpisodeWatchedBatch(
		r.Context(),
		user.ID,
		r.PathValue("mediaType"),
		int64(tmdbID),
		seasonNumber,
		queryString(r, "variant", "main"),
		request,
	)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, response)
}

func (s *Server) handleLibraryGetSeasonEntry(w http.ResponseWriter, r *http.Request) {
	user, ok := s.requireAuthenticatedUser(w, r)
	if !ok {
		return
	}
	tmdbID, ok := pathInt(w, r, "tmdbID")
	if !ok {
		return
	}
	seasonNumber, ok := pathInt(w, r, "seasonNumber")
	if !ok {
		return
	}
	response, err := s.requireLibrary().GetSeasonEntry(
		r.Context(),
		user.ID,
		r.PathValue("mediaType"),
		int64(tmdbID),
		seasonNumber,
		queryString(r, "variant", "main"),
	)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, response)
}

func (s *Server) handleLibraryUpsertSeasonEntry(w http.ResponseWriter, r *http.Request) {
	user, ok := s.requireAuthenticatedUser(w, r)
	if !ok {
		return
	}
	tmdbID, ok := pathInt(w, r, "tmdbID")
	if !ok {
		return
	}
	seasonNumber, ok := pathInt(w, r, "seasonNumber")
	if !ok {
		return
	}
	var request library.SeasonEntryRequest
	if !decodeJSON(w, r, &request) {
		return
	}
	response, err := s.requireLibrary().UpsertSeasonEntry(
		r.Context(),
		user.ID,
		r.PathValue("mediaType"),
		int64(tmdbID),
		seasonNumber,
		queryString(r, "variant", "main"),
		request,
	)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, response)
}

func (s *Server) handleLibraryGetSeasonRewatch(w http.ResponseWriter, r *http.Request) {
	user, ok := s.requireAuthenticatedUser(w, r)
	if !ok {
		return
	}
	tmdbID, ok := pathInt(w, r, "tmdbID")
	if !ok {
		return
	}
	seasonNumber, ok := pathInt(w, r, "seasonNumber")
	if !ok {
		return
	}
	response, err := s.requireLibrary().GetSeasonRewatch(
		r.Context(),
		user.ID,
		r.PathValue("mediaType"),
		int64(tmdbID),
		seasonNumber,
		queryString(r, "variant", "main"),
	)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, response)
}

func (s *Server) handleLibraryStartSeasonRewatch(w http.ResponseWriter, r *http.Request) {
	user, ok := s.requireAuthenticatedUser(w, r)
	if !ok {
		return
	}
	tmdbID, ok := pathInt(w, r, "tmdbID")
	if !ok {
		return
	}
	seasonNumber, ok := pathInt(w, r, "seasonNumber")
	if !ok {
		return
	}
	response, err := s.requireLibrary().StartSeasonRewatch(
		r.Context(),
		user.ID,
		r.PathValue("mediaType"),
		int64(tmdbID),
		seasonNumber,
		queryString(r, "variant", "main"),
	)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, response)
}

func (s *Server) handleLibrarySetRewatchEpisode(w http.ResponseWriter, r *http.Request) {
	user, ok := s.requireAuthenticatedUser(w, r)
	if !ok {
		return
	}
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
	var request library.EpisodeProgressRequest
	if !decodeJSON(w, r, &request) {
		return
	}
	response, err := s.requireLibrary().SetRewatchEpisodeWatched(
		r.Context(),
		user.ID,
		r.PathValue("mediaType"),
		int64(tmdbID),
		seasonNumber,
		episodeNumber,
		queryString(r, "variant", "main"),
		request,
	)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, response)
}

func (s *Server) handleLibrarySetRewatchEpisodeBatch(w http.ResponseWriter, r *http.Request) {
	user, ok := s.requireAuthenticatedUser(w, r)
	if !ok {
		return
	}
	tmdbID, ok := pathInt(w, r, "tmdbID")
	if !ok {
		return
	}
	seasonNumber, ok := pathInt(w, r, "seasonNumber")
	if !ok {
		return
	}
	var request library.EpisodeProgressBatchRequest
	if !decodeJSON(w, r, &request) {
		return
	}
	response, err := s.requireLibrary().SetRewatchEpisodeWatchedBatch(
		r.Context(),
		user.ID,
		r.PathValue("mediaType"),
		int64(tmdbID),
		seasonNumber,
		queryString(r, "variant", "main"),
		request,
	)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, response)
}
