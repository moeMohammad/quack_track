package library

import (
	"context"
	"encoding/json"
	"math"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode/utf8"
	"uuid"

	"quacktrack/backend/internal/catalog"
	"quacktrack/backend/internal/paging"
	"quacktrack/backend/internal/timefmt"
)

const (
	maxCalendarEpisodesPerShow = 30
	maxConcurrentShowLookups   = 8
	maxFollowingStatuses       = 50
	maxActivityBodyLength      = 280
)

type Store interface {
	FindMedia(ctx context.Context, mediaType string, tmdbID int64, variant string) (Media, bool, error)
	SaveMedia(ctx context.Context, media Media) (Media, error)
	SyncMedia(ctx context.Context, mediaType string, tmdbID int64, variant string, detail catalog.MediaDetail) error
	FindEntry(ctx context.Context, userID string, mediaID string) (Entry, bool, error)
	ListEntriesWithMedia(ctx context.Context, userID string, mediaType string, status string, inProgressOnly bool) ([]EntryWithMedia, error)
	PageEntriesWithMedia(ctx context.Context, userID string, mediaType string, status string, sortField string, direction string, limit int, offset int) ([]EntryWithMedia, int64, error)
	BatchEnrichEntries(ctx context.Context, tvEntryIDs []string, movieEntryIDs []string) (BatchEntryEnrichment, error)
	CountEntriesByStatus(ctx context.Context, userID string, mediaType string) (LibraryStatusCountsResponse, error)
	ListWatchingTVMedia(ctx context.Context, userID string) ([]Media, error)
	SaveEntry(ctx context.Context, entry Entry) (Entry, error)
	// CompleteEntry leaves the score and favorite alone, so it cannot undo a
	// change saved since the entry was read.
	CompleteEntry(ctx context.Context, entryID string, completedAt time.Time) error
	DeleteEntry(ctx context.Context, userID string, mediaID string) error
	FindEpisodeProgress(ctx context.Context, libraryEntryID string, seasonNumber int) ([]EpisodeProgress, error)
	FindEpisodeProgressEntry(ctx context.Context, libraryEntryID string, seasonNumber int, episodeNumber int) (EpisodeProgress, bool, error)
	FindLastWatchedEpisode(ctx context.Context, libraryEntryID string) (EpisodeProgress, bool, error)
	SaveEpisodeProgress(ctx context.Context, progress EpisodeProgress) (EpisodeProgress, error)
	SaveEpisodeProgressBatch(ctx context.Context, libraryEntryID string, items []EpisodeBatchUpsertItem, now time.Time) (newlyWatched []int, err error)
	FindSeasonProgressForEntry(ctx context.Context, libraryEntryID string) ([]SeasonProgress, error)
	FindSeasonProgress(ctx context.Context, libraryEntryID string, seasonNumber int) (SeasonProgress, bool, error)
	SaveSeasonProgress(ctx context.Context, progress SeasonProgress) (SeasonProgress, error)
	SaveRewatchPass(ctx context.Context, pass RewatchPass) (RewatchPass, error)
	CountMovieRewatches(ctx context.Context, libraryEntryID string) (int, error)
	FindActiveSeasonRewatch(ctx context.Context, libraryEntryID string, seasonNumber int) (RewatchPass, bool, error)
	CountSeasonRewatches(ctx context.Context, libraryEntryID string, seasonNumber int) (int, error)
	CountCompletedSeasonRewatchesByEntry(ctx context.Context, libraryEntryID string) (map[int]int, error)
	FindRewatchEpisodeProgress(ctx context.Context, rewatchPassID string, seasonNumber int) ([]RewatchEpisodeProgress, error)
	FindRewatchEpisodeProgressEntry(ctx context.Context, rewatchPassID string, seasonNumber int, episodeNumber int) (RewatchEpisodeProgress, bool, error)
	SaveRewatchEpisodeProgress(ctx context.Context, progress RewatchEpisodeProgress) (RewatchEpisodeProgress, error)
	SaveRewatchEpisodeProgressBatch(ctx context.Context, rewatchPassID string, seasonNumber int, items []RewatchEpisodeBatchUpsertItem, now time.Time) (newlyWatched []int, err error)
	CreateLibraryActivity(ctx context.Context, activity LibraryActivity) error
	// UpsertEpisodeRangeActivity atomically merges the activity into a recent
	// episode activity for the same entry/season (created at or after since),
	// or creates it as-is when none exists. merge receives the existing episode
	// numbers and returns the updated body, metadata, and first episode number.
	UpsertEpisodeRangeActivity(ctx context.Context, activity LibraryActivity, since time.Time, merge func(existingEpisodes []int) (body string, metadata string, firstEpisode int)) error
	ListFollowingStatuses(ctx context.Context, viewerID string, mediaType string, tmdbID int64, variant string, limit int) ([]FollowingStatusResponse, error)
}

type Catalog interface {
	MediaMetadata(context.Context, string, int) (catalog.MediaDetail, error)
	SpecialsDetail(context.Context, int) (catalog.MediaDetail, error)
	SeasonEpisodes(context.Context, string, int, int) ([]catalog.SeasonEpisode, error)
	FindByIMDbID(context.Context, string) (catalog.ExternalMatch, bool, error)
	MatchTitle(context.Context, string, string, *int) (int, bool, error)
}

// MediaStore is the part of a store that ResolveOrCreateMedia needs.
type MediaStore interface {
	FindMedia(ctx context.Context, mediaType string, tmdbID int64, variant string) (Media, bool, error)
	SaveMedia(ctx context.Context, media Media) (Media, error)
}

// MediaCatalog is the part of a catalog that ResolveOrCreateMedia needs.
type MediaCatalog interface {
	MediaMetadata(context.Context, string, int) (catalog.MediaDetail, error)
	SpecialsDetail(context.Context, int) (catalog.MediaDetail, error)
}

type Service struct {
	store   Store
	catalog Catalog
}

func NewService(store Store, catalog Catalog) *Service {
	return &Service{store: store, catalog: catalog}
}

func (s *Service) GetItem(ctx context.Context, userID string, mediaType string, tmdbID int64, variant string) (ItemResponse, error) {
	mediaType, variant, err := normalizeMedia(mediaType, variant)
	if err != nil {
		return ItemResponse{}, err
	}
	_, entry, ok, err := s.findUserEntry(ctx, userID, mediaType, tmdbID, variant)
	if err != nil {
		return ItemResponse{}, err
	}
	if !ok {
		return emptyItem(mediaType, tmdbID, variant), nil
	}
	return s.itemResponse(ctx, mediaType, tmdbID, variant, entry)
}

func (s *Service) findUserEntry(ctx context.Context, userID string, mediaType string, tmdbID int64, variant string) (Media, Entry, bool, error) {
	media, ok, err := s.store.FindMedia(ctx, mediaType, tmdbID, variant)
	if err != nil || !ok {
		return Media{}, Entry{}, false, err
	}
	entry, ok, err := s.store.FindEntry(ctx, userID, media.ID)
	return media, entry, ok, err
}

func (s *Service) ListFollowingStatusesForMedia(ctx context.Context, viewerID string, mediaType string, tmdbID int64, variant string) ([]FollowingStatusResponse, error) {
	mediaType, variant, err := normalizeMedia(mediaType, variant)
	if err != nil {
		return nil, err
	}
	return s.store.ListFollowingStatuses(ctx, viewerID, mediaType, tmdbID, variant, maxFollowingStatuses)
}

func (s *Service) UpsertItem(ctx context.Context, userID string, mediaType string, tmdbID int64, variant string, request UpsertItemRequest) (ItemResponse, error) {
	mediaType, variant, err := normalizeMedia(mediaType, variant)
	if err != nil {
		return ItemResponse{}, err
	}
	status, err := requestedStatus(request.Status)
	if err != nil {
		return ItemResponse{}, err
	}
	score, err := normalizeScore(request.Score)
	if err != nil {
		return ItemResponse{}, err
	}
	media, err := s.resolveOrCreateMedia(ctx, mediaType, tmdbID, variant)
	if err != nil {
		return ItemResponse{}, err
	}
	existing, exists, err := s.store.FindEntry(ctx, userID, media.ID)
	if err != nil {
		return ItemResponse{}, err
	}

	if status == "" {
		switch {
		case request.Score != nil && mediaType == "movie":
			status = "completed"
		case exists:
			status = existing.Status
		case request.Score != nil:
			status = "watching"
		default:
			return ItemResponse{}, NewHTTPError(400, "status is required")
		}
	}
	if mediaType == "movie" && status == "watching" {
		return ItemResponse{}, NewHTTPError(400, "Movies do not support 'watching' - use planning or completed")
	}
	var previousStatus *string
	if exists {
		previousStatus = &existing.Status
	}
	statusChanged := !exists || existing.Status != status
	if request.Score != nil {
		if err := s.requireMediaRateable(ctx, mediaType, int(tmdbID), variant); err != nil {
			return ItemResponse{}, err
		}
	}
	if statusChanged && status == "completed" {
		if err := s.requireFullyReleased(ctx, mediaType, int(tmdbID)); err != nil {
			return ItemResponse{}, err
		}
	}

	now := time.Now().UTC()
	entry := existing
	if !exists {
		entry = Entry{
			UserID:           userID,
			MediaID:          media.ID,
			LastInteractedAt: now,
		}
	}
	entry.Status = status
	if score != nil {
		entry.Score = score
	}
	if startedAt := parseTimePointer(request.StartedAt); startedAt != nil {
		entry.StartedAt = startedAt
	} else if entry.StartedAt == nil && status == "watching" {
		entry.StartedAt = &now
	}
	completedAt := parseTimePointer(request.CompletedAt)
	if status == "completed" {
		if completedAt != nil {
			entry.CompletedAt = completedAt
		} else if entry.CompletedAt == nil {
			entry.CompletedAt = &now
		}
		if entry.StartedAt != nil && entry.CompletedAt != nil && entry.CompletedAt.Before(*entry.StartedAt) {
			entry.StartedAt = new(*entry.CompletedAt)
		}
	} else {
		entry.CompletedAt = nil
	}
	entry.LastInteractedAt = now

	saved, err := s.store.SaveEntry(ctx, entry)
	if err != nil {
		return ItemResponse{}, err
	}
	if statusChanged && status == "completed" && mediaType == "tv" {
		if variant == "specials" {
			if err := s.silentlyCompleteSpecials(ctx, saved, int(tmdbID)); err != nil {
				return ItemResponse{}, err
			}
		} else if err := s.silentlyCompleteEverySeason(ctx, saved, int(tmdbID)); err != nil {
			return ItemResponse{}, err
		}
	}
	if statusChanged {
		if err := s.store.CreateLibraryActivity(ctx, libraryStatusActivity(userID, media, saved, previousStatus, status)); err != nil {
			return ItemResponse{}, err
		}
	}
	return s.itemResponse(ctx, mediaType, tmdbID, variant, saved)
}

func (s *Service) DeleteItem(ctx context.Context, userID string, mediaType string, tmdbID int64, variant string) error {
	mediaType, variant, err := normalizeMedia(mediaType, variant)
	if err != nil {
		return err
	}
	media, ok, err := s.store.FindMedia(ctx, mediaType, tmdbID, variant)
	if err != nil || !ok {
		return err
	}
	return s.store.DeleteEntry(ctx, userID, media.ID)
}

func (s *Service) ToggleFavorite(ctx context.Context, userID string, mediaType string, tmdbID int64, variant string) (FavoriteResponse, error) {
	mediaType, variant, err := normalizeMedia(mediaType, variant)
	if err != nil {
		return FavoriteResponse{}, err
	}
	media, err := s.resolveOrCreateMedia(ctx, mediaType, tmdbID, variant)
	if err != nil {
		return FavoriteResponse{}, err
	}
	entry, exists, err := s.store.FindEntry(ctx, userID, media.ID)
	if err != nil {
		return FavoriteResponse{}, err
	}
	now := time.Now().UTC()
	if !exists {
		entry = Entry{
			UserID:           userID,
			MediaID:          media.ID,
			Status:           "planning",
			LastInteractedAt: now,
		}
	}
	entry.Favorite = !entry.Favorite
	if entry.Favorite {
		entry.FavoritedAt = &now
	} else {
		entry.FavoritedAt = nil
	}
	entry.LastInteractedAt = now
	saved, err := s.store.SaveEntry(ctx, entry)
	if err != nil {
		return FavoriteResponse{}, err
	}
	if !exists {
		if err := s.store.CreateLibraryActivity(ctx, libraryStatusActivity(userID, media, saved, nil, "planning")); err != nil {
			return FavoriteResponse{}, err
		}
	}
	return FavoriteResponse{MediaType: mediaType, TMDBID: tmdbID, Favorite: saved.Favorite, MediaVariant: variant}, nil
}

func (s *Service) LogMovieRewatch(ctx context.Context, userID string, mediaType string, tmdbID int64) (RewatchPassResponse, error) {
	mediaType, variant, err := normalizeMedia(mediaType, "main")
	if err != nil {
		return RewatchPassResponse{}, err
	}
	if mediaType != "movie" {
		return RewatchPassResponse{}, NewHTTPError(400, "Movie rewatches are movie-only")
	}
	media, err := s.resolveOrCreateMedia(ctx, mediaType, tmdbID, variant)
	if err != nil {
		return RewatchPassResponse{}, err
	}
	entry, ok, err := s.store.FindEntry(ctx, userID, media.ID)
	if err != nil {
		return RewatchPassResponse{}, err
	}
	if !ok || entry.Status != "completed" {
		return RewatchPassResponse{}, NewHTTPError(400, "Complete the movie before logging a rewatch")
	}
	now := time.Now().UTC()
	pass, err := s.store.SaveRewatchPass(ctx, RewatchPass{
		LibraryEntryID: entry.ID,
		MediaType:      mediaType,
		Scope:          "movie",
		Status:         "completed",
		StartedAt:      now,
		CompletedAt:    &now,
	})
	if err != nil {
		return RewatchPassResponse{}, err
	}
	entry.LastInteractedAt = now
	if _, err := s.store.SaveEntry(ctx, entry); err != nil {
		return RewatchPassResponse{}, err
	}
	if err := s.store.CreateLibraryActivity(ctx, movieRewatchedActivity(userID, media, entry)); err != nil {
		return RewatchPassResponse{}, err
	}
	rewatches, err := s.store.CountMovieRewatches(ctx, entry.ID)
	if err != nil {
		return RewatchPassResponse{}, err
	}
	return RewatchPassResponse{
		MediaType:    mediaType,
		TMDBID:       tmdbID,
		Scope:        pass.Scope,
		SeasonNumber: pass.SeasonNumber,
		Status:       pass.Status,
		StartedAt:    timefmt.RFC3339Pointer(&pass.StartedAt),
		CompletedAt:  timefmt.RFC3339Pointer(pass.CompletedAt),
		Rewatches:    rewatches,
	}, nil
}

func (s *Service) ListForUser(ctx context.Context, userID string, mediaType string, status string) ([]LibraryItemDetailResponse, error) {
	mediaType, err := optionalMediaType(mediaType)
	if err != nil {
		return nil, err
	}
	status, err = requestedStatus(&status)
	if err != nil {
		return nil, err
	}
	rows, err := s.store.ListEntriesWithMedia(ctx, userID, mediaType, status, false)
	if err != nil {
		return nil, err
	}
	return s.enrichEntriesWithMedia(ctx, rows)
}

func (s *Service) CountsForUser(ctx context.Context, userID string, mediaType string) (LibraryStatusCountsResponse, error) {
	mediaType, err := requiredMediaType(mediaType)
	if err != nil {
		return LibraryStatusCountsResponse{}, err
	}
	return s.store.CountEntriesByStatus(ctx, userID, mediaType)
}

func (s *Service) PageForUser(ctx context.Context, userID string, mediaType string, status string, sortField string, direction string, page int, size int) (PagedResponse[LibraryItemDetailResponse], error) {
	mediaType, err := requiredMediaType(mediaType)
	if err != nil {
		return PagedResponse[LibraryItemDetailResponse]{}, err
	}
	status, err = requiredStatus(status)
	if err != nil {
		return PagedResponse[LibraryItemDetailResponse]{}, err
	}
	sortField, err = profileSortField(sortField)
	if err != nil {
		return PagedResponse[LibraryItemDetailResponse]{}, err
	}
	direction, err = sortDirection(direction)
	if err != nil {
		return PagedResponse[LibraryItemDetailResponse]{}, err
	}
	page, size = paging.Clamp(page, size, 1, 50)
	rows, total, err := s.store.PageEntriesWithMedia(ctx, userID, mediaType, status, sortField, direction, size, page*size)
	if err != nil {
		return PagedResponse[LibraryItemDetailResponse]{}, err
	}
	items, err := s.enrichEntriesWithMedia(ctx, rows)
	if err != nil {
		return PagedResponse[LibraryItemDetailResponse]{}, err
	}
	return paging.New(items, page, size, total), nil
}

func (s *Service) GetSeasonRewatch(ctx context.Context, userID string, mediaType string, tmdbID int64, seasonNumber int, variant string) (RewatchProgressResponse, error) {
	mediaType, variant, effectiveSeasonNumber, err := normalizeSeasonTarget(mediaType, variant, seasonNumber)
	if err != nil {
		return RewatchProgressResponse{}, err
	}
	_, entry, ok, err := s.findUserEntry(ctx, userID, mediaType, tmdbID, variant)
	if err != nil {
		return RewatchProgressResponse{}, err
	}
	if !ok {
		return emptyRewatchProgress(mediaType, tmdbID, effectiveSeasonNumber), nil
	}
	pass, ok, err := s.store.FindActiveSeasonRewatch(ctx, entry.ID, effectiveSeasonNumber)
	if err != nil {
		return RewatchProgressResponse{}, err
	}
	seasonRewatches, err := s.store.CountSeasonRewatches(ctx, entry.ID, effectiveSeasonNumber)
	if err != nil {
		return RewatchProgressResponse{}, err
	}
	if !ok {
		response := emptyRewatchProgress(mediaType, tmdbID, effectiveSeasonNumber)
		response.SeasonRewatches = seasonRewatches
		return response, nil
	}
	return s.rewatchProgressResponse(ctx, mediaType, tmdbID, effectiveSeasonNumber, pass, seasonRewatches)
}

func (s *Service) StartSeasonRewatch(ctx context.Context, userID string, mediaType string, tmdbID int64, seasonNumber int, variant string) (RewatchProgressResponse, error) {
	mediaType, variant, effectiveSeasonNumber, err := normalizeSeasonTarget(mediaType, variant, seasonNumber)
	if err != nil {
		return RewatchProgressResponse{}, err
	}
	media, err := s.resolveOrCreateMedia(ctx, mediaType, tmdbID, variant)
	if err != nil {
		return RewatchProgressResponse{}, err
	}
	entry, ok, err := s.store.FindEntry(ctx, userID, media.ID)
	if err != nil {
		return RewatchProgressResponse{}, err
	}
	if !ok {
		return RewatchProgressResponse{}, NewHTTPError(400, "Complete this season before starting a rewatch")
	}
	if err := s.requireCompletedSeason(ctx, entry.ID, effectiveSeasonNumber); err != nil {
		return RewatchProgressResponse{}, err
	}
	pass, ok, err := s.store.FindActiveSeasonRewatch(ctx, entry.ID, effectiveSeasonNumber)
	if err != nil {
		return RewatchProgressResponse{}, err
	}
	if !ok {
		now := time.Now().UTC()
		pass, err = s.store.SaveRewatchPass(ctx, RewatchPass{
			LibraryEntryID: entry.ID,
			MediaType:      mediaType,
			Scope:          "season",
			SeasonNumber:   &effectiveSeasonNumber,
			Status:         "active",
			StartedAt:      now,
		})
		if err != nil {
			return RewatchProgressResponse{}, err
		}
	}
	entry.LastInteractedAt = time.Now().UTC()
	if _, err := s.store.SaveEntry(ctx, entry); err != nil {
		return RewatchProgressResponse{}, err
	}
	seasonRewatches, err := s.store.CountSeasonRewatches(ctx, entry.ID, effectiveSeasonNumber)
	if err != nil {
		return RewatchProgressResponse{}, err
	}
	return s.rewatchProgressResponse(ctx, mediaType, tmdbID, effectiveSeasonNumber, pass, seasonRewatches)
}

func (s *Service) SetRewatchEpisodeWatched(ctx context.Context, userID string, mediaType string, tmdbID int64, seasonNumber int, episodeNumber int, variant string, request EpisodeProgressRequest) (RewatchEpisodeProgressEntry, error) {
	if episodeNumber <= 0 {
		return RewatchEpisodeProgressEntry{}, NewHTTPError(400, "Invalid episode number")
	}
	mediaType, effectiveSeasonNumber, media, pass, entry, err := s.activeRewatchPass(ctx, userID, mediaType, tmdbID, seasonNumber, variant)
	if err != nil {
		return RewatchEpisodeProgressEntry{}, err
	}
	if request.Watched {
		if err := s.requireEpisodeAired(ctx, int(tmdbID), effectiveSeasonNumber, episodeNumber); err != nil {
			return RewatchEpisodeProgressEntry{}, err
		}
	}
	_, wasWatched, err := s.setRewatchEpisode(ctx, pass.ID, effectiveSeasonNumber, episodeNumber, request.Watched)
	if err != nil {
		return RewatchEpisodeProgressEntry{}, err
	}
	passCompleted := false
	if request.Watched && !wasWatched {
		if err := s.createEpisodeRangeActivity(ctx, userID, media, entry, "episode_rewatched", "Rewatched", effectiveSeasonNumber, []int{episodeNumber}); err != nil {
			return RewatchEpisodeProgressEntry{}, err
		}
		passCompleted, err = s.maybeCompleteSeasonRewatch(ctx, userID, media, entry, pass, int(tmdbID), effectiveSeasonNumber)
		if err != nil {
			return RewatchEpisodeProgressEntry{}, err
		}
	}
	seasonRewatches, err := s.store.CountSeasonRewatches(ctx, entry.ID, effectiveSeasonNumber)
	if err != nil {
		return RewatchEpisodeProgressEntry{}, err
	}
	return RewatchEpisodeProgressEntry{
		MediaType:       mediaType,
		TMDBID:          tmdbID,
		SeasonNumber:    effectiveSeasonNumber,
		EpisodeNumber:   episodeNumber,
		Watched:         request.Watched,
		PassCompleted:   passCompleted,
		SeasonRewatches: seasonRewatches,
	}, nil
}

func (s *Service) SetRewatchEpisodeWatchedBatch(ctx context.Context, userID string, mediaType string, tmdbID int64, seasonNumber int, variant string, request EpisodeProgressBatchRequest) (RewatchEpisodeProgressBatchResponse, error) {
	mediaType, effectiveSeasonNumber, media, pass, entry, err := s.activeRewatchPass(ctx, userID, mediaType, tmdbID, seasonNumber, variant)
	if err != nil {
		return RewatchEpisodeProgressBatchResponse{}, err
	}
	accepted := make([]RewatchEpisodeProgressEntry, 0, len(request.Changes))
	rejected := []int{}
	seen := map[int]bool{}
	episodes := s.seasonEpisodesOrEmpty(ctx, int(tmdbID), effectiveSeasonNumber)
	newlyWatched := []int{}
	batchItems := make([]RewatchEpisodeBatchUpsertItem, 0, len(request.Changes))
	for _, change := range request.Changes {
		if change.EpisodeNumber <= 0 || (change.Watched && isKnownUnairedEpisode(episodes, change.EpisodeNumber)) {
			rejected = append(rejected, change.EpisodeNumber)
			continue
		}
		if seen[change.EpisodeNumber] {
			continue
		}
		seen[change.EpisodeNumber] = true
		batchItems = append(batchItems, RewatchEpisodeBatchUpsertItem(change))
		accepted = append(accepted, RewatchEpisodeProgressEntry{
			MediaType:     mediaType,
			TMDBID:        tmdbID,
			SeasonNumber:  effectiveSeasonNumber,
			EpisodeNumber: change.EpisodeNumber,
			Watched:       change.Watched,
		})
	}
	if len(batchItems) > 0 {
		newlyWatched, err = s.store.SaveRewatchEpisodeProgressBatch(ctx, pass.ID, effectiveSeasonNumber, batchItems, time.Now().UTC())
		if err != nil {
			return RewatchEpisodeProgressBatchResponse{}, err
		}
	}
	passCompleted := false
	if len(newlyWatched) > 0 {
		if err := s.createEpisodeRangeActivity(ctx, userID, media, entry, "episode_rewatched", "Rewatched", effectiveSeasonNumber, newlyWatched); err != nil {
			return RewatchEpisodeProgressBatchResponse{}, err
		}
		passCompleted, err = s.maybeCompleteSeasonRewatch(ctx, userID, media, entry, pass, int(tmdbID), effectiveSeasonNumber)
		if err != nil {
			return RewatchEpisodeProgressBatchResponse{}, err
		}
	}
	seasonRewatches, err := s.store.CountSeasonRewatches(ctx, entry.ID, effectiveSeasonNumber)
	if err != nil {
		return RewatchEpisodeProgressBatchResponse{}, err
	}
	for i := range accepted {
		accepted[i].PassCompleted = passCompleted
		accepted[i].SeasonRewatches = seasonRewatches
	}
	return RewatchEpisodeProgressBatchResponse{
		MediaType:              mediaType,
		TMDBID:                 tmdbID,
		SeasonNumber:           effectiveSeasonNumber,
		Accepted:               accepted,
		RejectedEpisodeNumbers: rejected,
		PassCompleted:          passCompleted,
		SeasonRewatches:        seasonRewatches,
	}, nil
}

func (s *Service) GetEpisodeProgress(ctx context.Context, userID string, mediaType string, tmdbID int64, seasonNumber int, variant string) (EpisodeProgressResponse, error) {
	mediaType, variant, effectiveSeasonNumber, err := normalizeSeasonTarget(mediaType, variant, seasonNumber)
	if err != nil {
		return EpisodeProgressResponse{}, err
	}
	_, entry, ok, err := s.findUserEntry(ctx, userID, mediaType, tmdbID, variant)
	if err != nil {
		return EpisodeProgressResponse{}, err
	}
	if !ok {
		return EpisodeProgressResponse{MediaType: mediaType, TMDBID: tmdbID, SeasonNumber: effectiveSeasonNumber, Episodes: []EpisodeProgressItem{}}, nil
	}
	rows, err := s.store.FindEpisodeProgress(ctx, entry.ID, effectiveSeasonNumber)
	if err != nil {
		return EpisodeProgressResponse{}, err
	}
	episodes := make([]EpisodeProgressItem, 0, len(rows))
	for _, row := range rows {
		episodes = append(episodes, EpisodeProgressItem{EpisodeNumber: row.EpisodeNumber, Watched: row.Watched})
	}
	return EpisodeProgressResponse{MediaType: mediaType, TMDBID: tmdbID, SeasonNumber: effectiveSeasonNumber, Episodes: episodes}, nil
}

func (s *Service) SetEpisodeWatched(ctx context.Context, userID string, mediaType string, tmdbID int64, seasonNumber int, episodeNumber int, variant string, request EpisodeProgressRequest) (EpisodeProgressEntry, error) {
	mediaType, variant, effectiveSeasonNumber, err := normalizeSeasonTarget(mediaType, variant, seasonNumber)
	if err != nil {
		return EpisodeProgressEntry{}, err
	}
	if episodeNumber <= 0 {
		return EpisodeProgressEntry{}, NewHTTPError(400, "Invalid episode number")
	}
	if request.Watched {
		if err := s.requireEpisodeAired(ctx, int(tmdbID), effectiveSeasonNumber, episodeNumber); err != nil {
			return EpisodeProgressEntry{}, err
		}
	}
	media, err := s.resolveOrCreateMedia(ctx, mediaType, tmdbID, variant)
	if err != nil {
		return EpisodeProgressEntry{}, err
	}
	response := EpisodeProgressEntry{MediaType: mediaType, TMDBID: tmdbID, SeasonNumber: effectiveSeasonNumber, EpisodeNumber: episodeNumber, Watched: request.Watched}
	entry, _, err := s.store.FindEntry(ctx, userID, media.ID)
	if err != nil {
		return EpisodeProgressEntry{}, err
	}
	watched, err := s.watchedEpisodes(ctx, entry.ID, effectiveSeasonNumber)
	if err != nil {
		return EpisodeProgressEntry{}, err
	}
	if watched[episodeNumber] == request.Watched {
		return response, nil
	}
	entry, err = s.ensureWatchingEntry(ctx, userID, media)
	if err != nil {
		return EpisodeProgressEntry{}, err
	}
	_, wasWatched, err := s.setEpisode(ctx, entry.ID, effectiveSeasonNumber, episodeNumber, request.Watched)
	if err != nil {
		return EpisodeProgressEntry{}, err
	}
	if request.Watched && !wasWatched {
		err = s.promoteSeasonToWatching(ctx, entry.ID, effectiveSeasonNumber)
	} else if !request.Watched {
		err = s.reopenCompletedSeason(ctx, entry.ID, effectiveSeasonNumber)
	}
	if err != nil {
		return EpisodeProgressEntry{}, err
	}
	if _, err := s.syncSeasonProgressCounts(ctx, entry.ID, effectiveSeasonNumber); err != nil {
		return EpisodeProgressEntry{}, err
	}
	seasonCompleted := false
	if request.Watched && !wasWatched {
		seasonCompleted, err = s.maybeCompleteSeason(ctx, userID, media, entry, int(tmdbID), effectiveSeasonNumber, nil)
		if err != nil {
			return EpisodeProgressEntry{}, err
		}
		if !seasonCompleted {
			if err := s.createEpisodeRangeActivity(ctx, userID, media, entry, "episode_watched", "Watched", effectiveSeasonNumber, []int{episodeNumber}); err != nil {
				return EpisodeProgressEntry{}, err
			}
		}
	}
	return response, nil
}

func (s *Service) SetEpisodeWatchedBatch(ctx context.Context, userID string, mediaType string, tmdbID int64, seasonNumber int, variant string, request EpisodeProgressBatchRequest) (EpisodeProgressBatchResponse, error) {
	mediaType, variant, effectiveSeasonNumber, err := normalizeSeasonTarget(mediaType, variant, seasonNumber)
	if err != nil {
		return EpisodeProgressBatchResponse{}, err
	}
	episodes := s.seasonEpisodesOrEmpty(ctx, int(tmdbID), effectiveSeasonNumber)
	media, err := s.resolveOrCreateMedia(ctx, mediaType, tmdbID, variant)
	if err != nil {
		return EpisodeProgressBatchResponse{}, err
	}
	entry, _, err := s.store.FindEntry(ctx, userID, media.ID)
	if err != nil {
		return EpisodeProgressBatchResponse{}, err
	}
	watched, err := s.watchedEpisodes(ctx, entry.ID, effectiveSeasonNumber)
	if err != nil {
		return EpisodeProgressBatchResponse{}, err
	}
	accepted := make([]EpisodeProgressEntry, 0, len(request.Changes))
	rejected := []int{}
	seen := map[int]bool{}
	batchItems := make([]EpisodeBatchUpsertItem, 0, len(request.Changes))
	for _, change := range request.Changes {
		if change.EpisodeNumber <= 0 || (change.Watched && isKnownUnairedEpisode(episodes, change.EpisodeNumber)) {
			rejected = append(rejected, change.EpisodeNumber)
			continue
		}
		if seen[change.EpisodeNumber] {
			continue
		}
		seen[change.EpisodeNumber] = true
		if watched[change.EpisodeNumber] != change.Watched {
			batchItems = append(batchItems, EpisodeBatchUpsertItem{
				SeasonNumber:  effectiveSeasonNumber,
				EpisodeNumber: change.EpisodeNumber,
				Watched:       change.Watched,
			})
		}
		accepted = append(accepted, EpisodeProgressEntry{MediaType: mediaType, TMDBID: tmdbID, SeasonNumber: effectiveSeasonNumber, EpisodeNumber: change.EpisodeNumber, Watched: change.Watched})
	}
	response := EpisodeProgressBatchResponse{
		MediaType:              mediaType,
		TMDBID:                 tmdbID,
		SeasonNumber:           effectiveSeasonNumber,
		Accepted:               accepted,
		RejectedEpisodeNumbers: rejected,
	}
	if len(batchItems) == 0 {
		return response, nil
	}
	entry, err = s.ensureWatchingEntry(ctx, userID, media)
	if err != nil {
		return EpisodeProgressBatchResponse{}, err
	}
	newlyWatched, err := s.store.SaveEpisodeProgressBatch(ctx, entry.ID, batchItems, time.Now().UTC())
	if err != nil {
		return EpisodeProgressBatchResponse{}, err
	}
	if len(newlyWatched) > 0 {
		err = s.promoteSeasonToWatching(ctx, entry.ID, effectiveSeasonNumber)
	} else {
		err = s.reopenCompletedSeason(ctx, entry.ID, effectiveSeasonNumber)
	}
	if err != nil {
		return EpisodeProgressBatchResponse{}, err
	}
	if _, err := s.syncSeasonProgressCounts(ctx, entry.ID, effectiveSeasonNumber); err != nil {
		return EpisodeProgressBatchResponse{}, err
	}
	if len(newlyWatched) > 0 {
		if err := s.createEpisodeRangeActivity(ctx, userID, media, entry, "episode_watched", "Watched", effectiveSeasonNumber, newlyWatched); err != nil {
			return EpisodeProgressBatchResponse{}, err
		}
		if _, err := s.maybeCompleteSeason(ctx, userID, media, entry, int(tmdbID), effectiveSeasonNumber, episodes); err != nil {
			return EpisodeProgressBatchResponse{}, err
		}
	}
	return response, nil
}

func (s *Service) GetSeasonEntry(ctx context.Context, userID string, mediaType string, tmdbID int64, seasonNumber int, variant string) (SeasonEntryResponse, error) {
	mediaType, variant, effectiveSeasonNumber, err := normalizeSeasonTarget(mediaType, variant, seasonNumber)
	if err != nil {
		return SeasonEntryResponse{}, err
	}
	_, entry, ok, err := s.findUserEntry(ctx, userID, mediaType, tmdbID, variant)
	if err != nil {
		return SeasonEntryResponse{}, err
	}
	if !ok {
		return emptySeasonEntry(mediaType, tmdbID, effectiveSeasonNumber), nil
	}
	season, ok, err := s.store.FindSeasonProgress(ctx, entry.ID, effectiveSeasonNumber)
	if err != nil {
		return SeasonEntryResponse{}, err
	}
	if !ok {
		return emptySeasonEntry(mediaType, tmdbID, effectiveSeasonNumber), nil
	}
	return seasonEntryResponse(mediaType, tmdbID, season), nil
}

func (s *Service) UpsertSeasonEntry(ctx context.Context, userID string, mediaType string, tmdbID int64, seasonNumber int, variant string, request SeasonEntryRequest) (SeasonEntryResponse, error) {
	mediaType, variant, effectiveSeasonNumber, err := normalizeSeasonTarget(mediaType, variant, seasonNumber)
	if err != nil {
		return SeasonEntryResponse{}, err
	}
	status, err := requestedStatus(request.Status)
	if err != nil {
		return SeasonEntryResponse{}, err
	}
	score, err := normalizeScore(request.Score)
	if err != nil {
		return SeasonEntryResponse{}, err
	}
	if request.Score != nil {
		if err := s.requireSeasonRateable(ctx, int(tmdbID), effectiveSeasonNumber, variant, "Cannot rate this season before it has premiered"); err != nil {
			return SeasonEntryResponse{}, err
		}
	}
	media, err := s.resolveOrCreateMedia(ctx, mediaType, tmdbID, variant)
	if err != nil {
		return SeasonEntryResponse{}, err
	}
	now := time.Now().UTC()
	entry, ok, err := s.store.FindEntry(ctx, userID, media.ID)
	if err != nil {
		return SeasonEntryResponse{}, err
	}
	entryExists := ok
	if !ok {
		entry = Entry{
			UserID:           userID,
			MediaID:          media.ID,
			Status:           "watching",
			StartedAt:        &now,
			LastInteractedAt: now,
		}
	}
	var season SeasonProgress
	seasonExists := false
	if entryExists {
		season, seasonExists, err = s.store.FindSeasonProgress(ctx, entry.ID, effectiveSeasonNumber)
		if err != nil {
			return SeasonEntryResponse{}, err
		}
	}
	if !seasonExists {
		season = SeasonProgress{
			LibraryEntryID: entry.ID,
			SeasonNumber:   effectiveSeasonNumber,
		}
	}
	previousSeasonStatus := season.Status
	seasonStatusChanged := status != "" && status != previousSeasonStatus
	if status == "completed" && previousSeasonStatus != "completed" {
		if err := s.requireSeasonFullyAired(ctx, int(tmdbID), effectiveSeasonNumber); err != nil {
			return SeasonEntryResponse{}, err
		}
	}
	switch status {
	case "watching", "paused", "dropped":
		entry.Status = status
		if entry.StartedAt == nil {
			entry.StartedAt = &now
		}
		entry.CompletedAt = nil
	}
	entry.LastInteractedAt = now
	entry, err = s.store.SaveEntry(ctx, entry)
	if err != nil {
		return SeasonEntryResponse{}, err
	}
	season.LibraryEntryID = entry.ID
	effectiveStatus := season.Status
	if status != "" {
		season.Status = status
		effectiveStatus = status
	}
	if score != nil {
		season.Score = score
	}
	if request.Rewatches != nil {
		season.Rewatches = max(0, *request.Rewatches)
	}
	if startedAt := parseTimePointer(request.StartedAt); startedAt != nil {
		season.StartedAtOverride = startedAt
	}
	completedAt := parseTimePointer(request.CompletedAt)
	if effectiveStatus == "completed" {
		if completedAt != nil {
			season.CompletedAtOverride = completedAt
		} else if season.CompletedAtOverride == nil && season.LastWatchedAt == nil {
			season.CompletedAtOverride = &now
		}
		clampSeasonStartedOverrideToCompleted(&season)
	} else if status != "" {
		season.CompletedAtOverride = nil
	}

	saved, err := s.store.SaveSeasonProgress(ctx, season)
	if err != nil {
		return SeasonEntryResponse{}, err
	}
	if seasonStatusChanged {
		if err := s.store.CreateLibraryActivity(ctx, seasonStatusActivity(userID, media, entry, effectiveSeasonNumber, previousSeasonStatus, status)); err != nil {
			return SeasonEntryResponse{}, err
		}
	}
	if status == "completed" {
		if _, err := s.silentlyMarkSeasonEpisodesWatched(ctx, entry.ID, mediaType, int(tmdbID), effectiveSeasonNumber); err != nil {
			return SeasonEntryResponse{}, err
		}
		refreshed, err := s.syncSeasonProgressCounts(ctx, entry.ID, effectiveSeasonNumber)
		if err != nil {
			return SeasonEntryResponse{}, err
		}
		if refreshed.ID != "" {
			saved = refreshed
		}
		saved.Status = "completed"
		saved.Completed = true
		if saved.CompletedAtOverride == nil && saved.LastWatchedAt == nil {
			saved.CompletedAtOverride = &now
		}
		clampSeasonStartedOverrideToCompleted(&saved)
		saved, err = s.store.SaveSeasonProgress(ctx, saved)
		if err != nil {
			return SeasonEntryResponse{}, err
		}
		if err := s.maybeCompleteShow(ctx, userID, media, entry, int(tmdbID)); err != nil {
			return SeasonEntryResponse{}, err
		}
	}
	return seasonEntryResponse(mediaType, tmdbID, saved), nil
}

func libraryStatusActivity(userID string, media Media, entry Entry, previousStatus *string, newStatus string) LibraryActivity {
	return LibraryActivity{
		ActorID:        userID,
		ActivityType:   "status_changed",
		MediaID:        media.ID,
		LibraryEntryID: entry.ID,
		Body:           libraryStatusBody(media, newStatus),
		Metadata:       statusMetadata(previousStatus, newStatus),
	}
}

func seasonStatusActivity(userID string, media Media, entry Entry, seasonNumber int, previousStatus string, newStatus string) LibraryActivity {
	var previous *string
	if previousStatus != "" {
		previous = &previousStatus
	}
	return LibraryActivity{
		ActorID:        userID,
		ActivityType:   "status_changed",
		MediaID:        media.ID,
		LibraryEntryID: entry.ID,
		Body:           seasonStatusBody(media, seasonNumber, newStatus),
		Metadata:       seasonStatusMetadata(previous, newStatus, seasonNumber),
	}
}

func movieRewatchedActivity(userID string, media Media, entry Entry) LibraryActivity {
	return LibraryActivity{
		ActorID:        userID,
		ActivityType:   "movie_rewatched",
		MediaID:        media.ID,
		LibraryEntryID: entry.ID,
		Body:           "Rewatched " + media.Title,
		Metadata:       "{}",
	}
}

func seasonRewatchedActivity(userID string, media Media, entry Entry, seasonNumber int) LibraryActivity {
	return LibraryActivity{
		ActorID:        userID,
		ActivityType:   "season_rewatched",
		MediaID:        media.ID,
		LibraryEntryID: entry.ID,
		Body:           "Rewatched Season " + strconv.Itoa(seasonNumber) + " of " + media.Title,
		Metadata:       `{"scope":"season","seasonNumber":` + strconv.Itoa(seasonNumber) + `}`,
	}
}

func showRewatchedActivity(userID string, media Media, entry Entry) LibraryActivity {
	return LibraryActivity{
		ActorID:        userID,
		ActivityType:   "show_rewatched",
		MediaID:        media.ID,
		LibraryEntryID: entry.ID,
		Body:           "Rewatched " + media.Title,
		Metadata:       `{"scope":"show"}`,
	}
}

func (s *Service) createEpisodeRangeActivity(ctx context.Context, userID string, media Media, entry Entry, activityType string, action string, seasonNumber int, episodeNumbers []int) error {
	normalized := normalizeEpisodeNumbers(episodeNumbers)
	if len(normalized) == 0 {
		return nil
	}
	activity := LibraryActivity{
		ActorID:        userID,
		ActivityType:   activityType,
		MediaID:        media.ID,
		LibraryEntryID: entry.ID,
		Body:           episodeRangeBody(action, media, seasonNumber, normalized),
		Metadata:       episodeRangeMetadata(seasonNumber, normalized),
		SeasonNumber:   &seasonNumber,
		EpisodeNumber:  new(normalized[0]),
	}
	since := time.Now().UTC().Add(-2 * time.Minute)
	return s.store.UpsertEpisodeRangeActivity(ctx, activity, since, func(existing []int) (string, string, int) {
		merged := normalizeEpisodeNumbers(append(existing, normalized...))
		return episodeRangeBody(action, media, seasonNumber, merged), episodeRangeMetadata(seasonNumber, merged), merged[0]
	})
}

func libraryStatusBody(media Media, status string) string {
	switch status {
	case "watching":
		return "Started watching " + media.Title
	case "completed":
		if media.MediaType == "movie" {
			return "Watched " + media.Title
		}
		return "Completed " + media.Title
	case "planning":
		return "Plans to watch " + media.Title
	case "paused":
		return "Paused " + media.Title
	case "dropped":
		return "Dropped " + media.Title
	default:
		return status + " " + media.Title
	}
}

func seasonStatusBody(media Media, seasonNumber int, status string) string {
	switch status {
	case "watching":
		return "Started watching Season " + strconv.Itoa(seasonNumber) + " of " + media.Title
	case "completed":
		return "Completed Season " + strconv.Itoa(seasonNumber) + " of " + media.Title
	case "planning":
		return "Plans to watch " + media.Title + " Season " + strconv.Itoa(seasonNumber)
	case "paused":
		return "Paused Season " + strconv.Itoa(seasonNumber) + " of " + media.Title
	case "dropped":
		return "Dropped Season " + strconv.Itoa(seasonNumber) + " of " + media.Title
	default:
		return status + " Season " + strconv.Itoa(seasonNumber) + " of " + media.Title
	}
}

func statusMetadata(previousStatus *string, newStatus string) string {
	previous := "null"
	if previousStatus != nil {
		previous = `"` + *previousStatus + `"`
	}
	return `{"status":"` + newStatus + `","previousStatus":` + previous + `}`
}

func seasonStatusMetadata(previousStatus *string, newStatus string, seasonNumber int) string {
	previous := "null"
	if previousStatus != nil {
		previous = `"` + *previousStatus + `"`
	}
	return `{"status":"` + newStatus + `","previousStatus":` + previous + `,"scope":"season","seasonNumber":` + strconv.Itoa(seasonNumber) + `}`
}

func normalizeEpisodeNumbers(episodeNumbers []int) []int {
	seen := map[int]bool{}
	values := []int{}
	for _, number := range episodeNumbers {
		if number <= 0 || seen[number] {
			continue
		}
		seen[number] = true
		values = append(values, number)
	}
	sort.Ints(values)
	return values
}

func episodeRangeBody(action string, media Media, seasonNumber int, episodeNumbers []int) string {
	episodeLabel := "Episode " + strconv.Itoa(episodeNumbers[0])
	if len(episodeNumbers) > 1 {
		episodeLabel = "Episodes " + episodeRangeLabel(episodeNumbers)
	}
	body := action + " Season " + strconv.Itoa(seasonNumber) + " " + episodeLabel + " of " + media.Title
	if utf8.RuneCountInString(body) > maxActivityBodyLength {
		return action + " " + strconv.Itoa(len(episodeNumbers)) + " episodes of Season " + strconv.Itoa(seasonNumber) + " of " + media.Title
	}
	return body
}

func episodeRangeLabel(episodeNumbers []int) string {
	ranges := []string{}
	start := episodeNumbers[0]
	previous := start
	for i := 1; i < len(episodeNumbers); i++ {
		current := episodeNumbers[i]
		if current == previous+1 {
			previous = current
			continue
		}
		ranges = append(ranges, formatEpisodeRange(start, previous))
		start = current
		previous = current
	}
	ranges = append(ranges, formatEpisodeRange(start, previous))
	return strings.Join(ranges, ", ")
}

func formatEpisodeRange(start int, finish int) string {
	if start == finish {
		return strconv.Itoa(start)
	}
	return strconv.Itoa(start) + "-" + strconv.Itoa(finish)
}

func episodeRangeMetadata(seasonNumber int, episodeNumbers []int) string {
	parts := make([]string, 0, len(episodeNumbers))
	for _, number := range episodeNumbers {
		parts = append(parts, strconv.Itoa(number))
	}
	return `{"scope":"episode_range","seasonNumber":` + strconv.Itoa(seasonNumber) + `,"episodeNumbers":[` + strings.Join(parts, ",") + `]}`
}

func EpisodeNumbersFromMetadata(metadata string, fallback *int) []int {
	type episodeMetadata struct {
		EpisodeNumbers []int `json:"episodeNumbers"`
	}
	var parsed episodeMetadata
	if strings.TrimSpace(metadata) != "" {
		if err := json.Unmarshal([]byte(metadata), &parsed); err == nil {
			if normalized := normalizeEpisodeNumbers(parsed.EpisodeNumbers); len(normalized) > 0 {
				return normalized
			}
		}
	}
	if fallback == nil {
		return nil
	}
	return []int{*fallback}
}

func (s *Service) PeekNextEpisode(ctx context.Context, userID string, mediaType string, tmdbID int64, variant string) (NextEpisodeInfoResponse, error) {
	mediaType, variant, err := normalizeMedia(mediaType, variant)
	if err != nil {
		return NextEpisodeInfoResponse{}, err
	}
	media, entry, ok, err := s.findUserEntry(ctx, userID, mediaType, tmdbID, variant)
	if err != nil {
		return NextEpisodeInfoResponse{}, err
	}
	if !ok {
		return NextEpisodeInfoResponse{}, nil
	}
	if mediaType == "movie" {
		if entry.Status != "completed" {
			media = s.refreshMovieMediaIfStale(ctx, media)
		}
		return NextEpisodeInfoResponse{CanAdvance: canAdvanceMovie(media, entry)}, nil
	}

	next, _, err := s.findNextAiredEpisode(ctx, entry.ID, int(tmdbID), variant)
	if err != nil {
		return NextEpisodeInfoResponse{}, err
	}
	last, lastOK, err := s.store.FindLastWatchedEpisode(ctx, entry.ID)
	if err != nil {
		return NextEpisodeInfoResponse{}, err
	}
	var lastWatched *EpisodePosition
	if lastOK {
		lastWatched = &EpisodePosition{SeasonNumber: last.SeasonNumber, EpisodeNumber: last.EpisodeNumber}
	}
	return NextEpisodeInfoResponse{CanAdvance: next != nil, NextEpisode: next, LastWatched: lastWatched}, nil
}

func (s *Service) MarkNextEpisode(ctx context.Context, userID string, mediaType string, tmdbID int64, variant string) (EpisodeProgressEntry, bool, error) {
	mediaType, variant, err := normalizeMedia(mediaType, variant)
	if err != nil {
		return EpisodeProgressEntry{}, false, err
	}
	if mediaType != "tv" {
		return EpisodeProgressEntry{}, false, NewHTTPError(400, "Episodes/seasons are TV-only")
	}
	media, err := s.resolveOrCreateMedia(ctx, mediaType, tmdbID, variant)
	if err != nil {
		return EpisodeProgressEntry{}, false, err
	}
	entry, _, err := s.store.FindEntry(ctx, userID, media.ID)
	if err != nil {
		return EpisodeProgressEntry{}, false, err
	}
	next, ok, err := s.findNextAiredEpisode(ctx, entry.ID, int(tmdbID), variant)
	if err != nil {
		return EpisodeProgressEntry{}, false, err
	}
	if !ok {
		return EpisodeProgressEntry{}, false, nil
	}
	entry, err = s.ensureWatchingEntry(ctx, userID, media)
	if err != nil {
		return EpisodeProgressEntry{}, false, err
	}
	if err := s.promoteSeasonToWatching(ctx, entry.ID, next.SeasonNumber); err != nil {
		return EpisodeProgressEntry{}, false, err
	}
	_, wasWatched, err := s.setEpisode(ctx, entry.ID, next.SeasonNumber, next.EpisodeNumber, true)
	if err != nil {
		return EpisodeProgressEntry{}, false, err
	}
	if _, err := s.syncSeasonProgressCounts(ctx, entry.ID, next.SeasonNumber); err != nil {
		return EpisodeProgressEntry{}, false, err
	}
	if !wasWatched {
		seasonCompleted, err := s.maybeCompleteSeason(ctx, userID, media, entry, int(tmdbID), next.SeasonNumber, nil)
		if err != nil {
			return EpisodeProgressEntry{}, false, err
		}
		if !seasonCompleted {
			if err := s.createEpisodeRangeActivity(ctx, userID, media, entry, "episode_watched", "Watched", next.SeasonNumber, []int{next.EpisodeNumber}); err != nil {
				return EpisodeProgressEntry{}, false, err
			}
		}
	}
	return EpisodeProgressEntry{
		MediaType:     mediaType,
		TMDBID:        tmdbID,
		SeasonNumber:  next.SeasonNumber,
		EpisodeNumber: next.EpisodeNumber,
		Watched:       true,
	}, true, nil
}

func (s *Service) AiringSoon(ctx context.Context, userID string) ([]AiringSoonResponse, error) {
	return s.upcomingForWatchedShows(ctx, userID, 1)
}

// UpcomingEpisodes lists future episodes of the shows a user is watching, for
// the calendar feed. Unlike Airing soon it looks past the next episode, so
// events stay on the calendar ahead of time.
func (s *Service) UpcomingEpisodes(ctx context.Context, userID string) ([]AiringSoonResponse, error) {
	return s.upcomingForWatchedShows(ctx, userID, maxCalendarEpisodesPerShow)
}

func (s *Service) upcomingForWatchedShows(ctx context.Context, userID string, limit int) ([]AiringSoonResponse, error) {
	shows, err := s.store.ListWatchingTVMedia(ctx, userID)
	if err != nil {
		return nil, err
	}
	now := time.Now().UTC()
	perShow := make([][]AiringSoonResponse, len(shows))
	// An import can leave hundreds of watched shows, and each one needs TMDB
	// calls, so looking them up one at a time would stall the Home page.
	slots := make(chan struct{}, maxConcurrentShowLookups)
	var workers sync.WaitGroup
	for index, media := range shows {
		workers.Go(func() {
			slots <- struct{}{}
			defer func() { <-slots }()
			perShow[index] = s.upcomingForShow(ctx, media, limit, now)
		})
	}
	workers.Wait()
	responses := []AiringSoonResponse{}
	for _, upcoming := range perShow {
		responses = append(responses, upcoming...)
	}
	sort.SliceStable(responses, func(i, j int) bool {
		left := airingSortKey(responses[i].AirDate)
		right := airingSortKey(responses[j].AirDate)
		if left == nil || right == nil {
			return right == nil && left != nil
		}
		return left.Before(*right)
	})
	return responses, nil
}

// upcomingForShow returns nothing when TMDB fails, so one bad title can't take
// down the whole list.
func (s *Service) upcomingForShow(ctx context.Context, media Media, limit int, now time.Time) []AiringSoonResponse {
	// TMDB's upcoming episodes belong to the main show.
	if media.Variant == "specials" {
		return nil
	}
	detail, err := s.catalog.MediaMetadata(ctx, "tv", int(media.TMDBID))
	if err != nil {
		return nil
	}
	if detail.NextEpisodeToAir == nil && isTVEnded(detail.Status) {
		return nil
	}
	if limit == 1 && detail.NextEpisodeToAir != nil &&
		detail.NextEpisodeToAir.SeasonNumber > 0 &&
		detail.NextEpisodeToAir.EpisodeNumber > 0 &&
		detail.NextEpisodeToAir.AirDate != nil &&
		airingTimestampAfter(*detail.NextEpisodeToAir.AirDate, now) {
		return []AiringSoonResponse{{
			MediaType:     "tv",
			TMDBID:        media.TMDBID,
			Title:         media.Title,
			PosterPath:    media.PosterPath,
			SeasonNumber:  detail.NextEpisodeToAir.SeasonNumber,
			EpisodeNumber: detail.NextEpisodeToAir.EpisodeNumber,
			AirDate:       detail.NextEpisodeToAir.AirDate,
		}}
	}
	startSeason, startEpisode := lastSeasonNumber(detail.Seasons), 1
	if detail.NextEpisodeToAir != nil {
		startSeason = detail.NextEpisodeToAir.SeasonNumber
		startEpisode = detail.NextEpisodeToAir.EpisodeNumber
	}
	if startSeason <= 0 {
		return nil
	}
	upcoming := []AiringSoonResponse{}
	for _, episode := range s.findUpcomingEpisodes(ctx, int(media.TMDBID), detail.Seasons, startSeason, startEpisode, limit, now) {
		upcoming = append(upcoming, AiringSoonResponse{
			MediaType:     "tv",
			TMDBID:        media.TMDBID,
			Title:         media.Title,
			PosterPath:    media.PosterPath,
			SeasonNumber:  episode.SeasonNumber,
			EpisodeNumber: episode.EpisodeNumber,
			AirDate:       episode.AirDate,
		})
	}
	return upcoming
}

func (s *Service) ensureWatchingEntry(ctx context.Context, userID string, media Media) (Entry, error) {
	now := time.Now().UTC()
	entry, ok, err := s.store.FindEntry(ctx, userID, media.ID)
	if err != nil {
		return Entry{}, err
	}
	if !ok {
		entry = Entry{
			UserID:           userID,
			MediaID:          media.ID,
			Status:           "watching",
			StartedAt:        &now,
			LastInteractedAt: now,
		}
		saved, err := s.store.SaveEntry(ctx, entry)
		if err != nil {
			return Entry{}, err
		}
		if err := s.store.CreateLibraryActivity(ctx, libraryStatusActivity(userID, media, saved, nil, "watching")); err != nil {
			return Entry{}, err
		}
		return saved, nil
	}
	if entry.Status != "watching" {
		entry.Status = "watching"
		if entry.StartedAt == nil {
			entry.StartedAt = &now
		}
		entry.CompletedAt = nil
	}
	entry.LastInteractedAt = now
	return s.store.SaveEntry(ctx, entry)
}

func (s *Service) promoteSeasonToWatching(ctx context.Context, libraryEntryID string, seasonNumber int) error {
	season, ok, err := s.store.FindSeasonProgress(ctx, libraryEntryID, seasonNumber)
	if err != nil {
		return err
	}
	if !ok {
		season = SeasonProgress{
			LibraryEntryID: libraryEntryID,
			SeasonNumber:   seasonNumber,
		}
	}
	if season.Status == "watching" && !season.Completed {
		return nil
	}
	season.Status = "watching"
	season.Completed = false
	season.CompletedAtOverride = nil
	_, err = s.store.SaveSeasonProgress(ctx, season)
	return err
}

// reopenCompletedSeason is for a season that just had an episode unwatched.
func (s *Service) reopenCompletedSeason(ctx context.Context, libraryEntryID string, seasonNumber int) error {
	season, _, err := s.store.FindSeasonProgress(ctx, libraryEntryID, seasonNumber)
	if err != nil || season.Status != "completed" {
		return err
	}
	return s.promoteSeasonToWatching(ctx, libraryEntryID, seasonNumber)
}

// watchedEpisodes accepts an empty libraryEntryID, for a title that is not in
// the library yet.
func (s *Service) watchedEpisodes(ctx context.Context, libraryEntryID string, seasonNumber int) (map[int]bool, error) {
	watched := map[int]bool{}
	if libraryEntryID == "" {
		return watched, nil
	}
	rows, err := s.store.FindEpisodeProgress(ctx, libraryEntryID, seasonNumber)
	if err != nil {
		return nil, err
	}
	for _, row := range rows {
		if row.Watched {
			watched[row.EpisodeNumber] = true
		}
	}
	return watched, nil
}

func (s *Service) requireCompletedSeason(ctx context.Context, libraryEntryID string, seasonNumber int) error {
	season, ok, err := s.store.FindSeasonProgress(ctx, libraryEntryID, seasonNumber)
	if err != nil {
		return err
	}
	if !ok || (!season.Completed && !isSeasonComplete(season)) {
		return NewHTTPError(400, "Complete this season before starting a rewatch")
	}
	return nil
}

func (s *Service) requireEpisodeAired(ctx context.Context, tmdbID int, seasonNumber int, episodeNumber int) error {
	episodes, err := s.catalog.SeasonEpisodes(ctx, "tv", tmdbID, seasonNumber)
	if err != nil {
		return nil
	}
	for _, episode := range episodes {
		if episode.EpisodeNumber != episodeNumber {
			continue
		}
		if episode.AirDate == nil || strings.TrimSpace(*episode.AirDate) == "" {
			return NewHTTPError(400, "This episode has no air date yet")
		}
		if isUnairedEpisode(episode) {
			return NewHTTPError(400, "This episode has not aired yet")
		}
		return nil
	}
	return nil
}

func (s *Service) requireFullyReleased(ctx context.Context, mediaType string, tmdbID int) error {
	detail, err := s.catalog.MediaMetadata(ctx, mediaType, tmdbID)
	if err != nil {
		return nil
	}
	if mediaType == "tv" {
		if !isTVEnded(detail.Status) {
			return NewHTTPError(400, "Cannot mark a show as completed until it has finished airing")
		}
		return nil
	}
	return requireReleasedDate(detail.ReleaseDate, "Cannot mark a movie as completed before it has been released")
}

func (s *Service) requireMediaRateable(ctx context.Context, mediaType string, tmdbID int, variant string) error {
	if mediaType == "movie" {
		detail, err := s.catalog.MediaMetadata(ctx, mediaType, tmdbID)
		if err != nil {
			return err
		}
		return requireReleasedDate(detail.ReleaseDate, "Cannot rate this movie before it has been released")
	}
	if variant == "specials" {
		return s.requireSeasonRateable(ctx, tmdbID, 0, variant, "Cannot rate these specials before they have premiered")
	}
	detail, err := s.catalog.MediaMetadata(ctx, mediaType, tmdbID)
	if err != nil {
		return err
	}
	return requireReleasedDate(detail.ReleaseDate, "Cannot rate this show before it has premiered")
}

func (s *Service) requireSeasonRateable(ctx context.Context, tmdbID int, seasonNumber int, variant string, message string) error {
	var detail catalog.MediaDetail
	var err error
	if variant == "specials" {
		detail, err = s.catalog.SpecialsDetail(ctx, tmdbID)
	} else {
		detail, err = s.catalog.MediaMetadata(ctx, "tv", tmdbID)
	}
	if err != nil {
		return err
	}
	for _, season := range detail.Seasons {
		if season.SeasonNumber == seasonNumber && parseCatalogDate(season.AirDate) != nil {
			return requireReleasedDate(season.AirDate, message)
		}
	}
	episodes, err := s.catalog.SeasonEpisodes(ctx, "tv", tmdbID, seasonNumber)
	if err != nil {
		return err
	}
	for _, episode := range episodes {
		if isReleasedDate(episode.AirDate) {
			return nil
		}
	}
	return NewHTTPError(400, message)
}

func (s *Service) requireSeasonFullyAired(ctx context.Context, tmdbID int, seasonNumber int) error {
	episodes, err := s.catalog.SeasonEpisodes(ctx, "tv", tmdbID, seasonNumber)
	if err != nil || len(episodes) == 0 {
		return nil
	}
	for _, episode := range episodes {
		if episode.AirDate == nil || strings.TrimSpace(*episode.AirDate) == "" {
			return NewHTTPError(400, "Cannot complete this season - some episodes have no air date yet")
		}
		if isUnairedEpisode(episode) {
			return NewHTTPError(400, "Cannot complete this season until all episodes have aired")
		}
	}
	return nil
}

func (s *Service) activeRewatchPass(ctx context.Context, userID string, mediaType string, tmdbID int64, seasonNumber int, variant string) (string, int, Media, RewatchPass, Entry, error) {
	mediaType, variant, effectiveSeasonNumber, err := normalizeSeasonTarget(mediaType, variant, seasonNumber)
	if err != nil {
		return "", 0, Media{}, RewatchPass{}, Entry{}, err
	}
	media, err := s.resolveOrCreateMedia(ctx, mediaType, tmdbID, variant)
	if err != nil {
		return "", 0, Media{}, RewatchPass{}, Entry{}, err
	}
	entry, ok, err := s.store.FindEntry(ctx, userID, media.ID)
	if err != nil {
		return "", 0, Media{}, RewatchPass{}, Entry{}, err
	}
	if !ok {
		return "", 0, Media{}, RewatchPass{}, Entry{}, NewHTTPError(400, "Start a season rewatch before marking rewatched episodes")
	}
	pass, ok, err := s.store.FindActiveSeasonRewatch(ctx, entry.ID, effectiveSeasonNumber)
	if err != nil {
		return "", 0, Media{}, RewatchPass{}, Entry{}, err
	}
	if !ok {
		return "", 0, Media{}, RewatchPass{}, Entry{}, NewHTTPError(400, "Start a season rewatch before marking rewatched episodes")
	}
	now := time.Now().UTC()
	entry.LastInteractedAt = now
	if _, err := s.store.SaveEntry(ctx, entry); err != nil {
		return "", 0, Media{}, RewatchPass{}, Entry{}, err
	}
	return mediaType, effectiveSeasonNumber, media, pass, entry, nil
}

func (s *Service) rewatchProgressResponse(ctx context.Context, mediaType string, tmdbID int64, seasonNumber int, pass RewatchPass, seasonRewatches int) (RewatchProgressResponse, error) {
	rows, err := s.store.FindRewatchEpisodeProgress(ctx, pass.ID, seasonNumber)
	if err != nil {
		return RewatchProgressResponse{}, err
	}
	episodes := make([]EpisodeProgressItem, 0, len(rows))
	for _, row := range rows {
		episodes = append(episodes, EpisodeProgressItem{EpisodeNumber: row.EpisodeNumber, Watched: row.Watched})
	}
	return RewatchProgressResponse{
		MediaType:       mediaType,
		TMDBID:          tmdbID,
		SeasonNumber:    seasonNumber,
		Status:          stringPointer(pass.Status),
		StartedAt:       timefmt.RFC3339Pointer(&pass.StartedAt),
		CompletedAt:     timefmt.RFC3339Pointer(pass.CompletedAt),
		SeasonRewatches: seasonRewatches,
		Episodes:        episodes,
	}, nil
}

func (s *Service) setRewatchEpisode(ctx context.Context, rewatchPassID string, seasonNumber int, episodeNumber int, watched bool) (RewatchEpisodeProgress, bool, error) {
	now := time.Now().UTC()
	progress, ok, err := s.store.FindRewatchEpisodeProgressEntry(ctx, rewatchPassID, seasonNumber, episodeNumber)
	if err != nil {
		return RewatchEpisodeProgress{}, false, err
	}
	if !ok {
		progress = RewatchEpisodeProgress{
			RewatchPassID: rewatchPassID,
			SeasonNumber:  seasonNumber,
			EpisodeNumber: episodeNumber,
		}
	}
	wasWatched := progress.Watched
	progress.Watched = watched
	if watched {
		progress.WatchedAt = &now
	} else {
		progress.WatchedAt = nil
	}
	saved, err := s.store.SaveRewatchEpisodeProgress(ctx, progress)
	return saved, wasWatched, err
}

func (s *Service) maybeCompleteSeasonRewatch(ctx context.Context, userID string, media Media, entry Entry, pass RewatchPass, tmdbID int, seasonNumber int) (bool, error) {
	if pass.Status == "completed" {
		return false, nil
	}
	episodes := s.seasonEpisodesOrEmpty(ctx, tmdbID, seasonNumber)
	aired := airedEpisodeNumbers(episodes)
	if len(aired) == 0 {
		return false, nil
	}
	rows, err := s.store.FindRewatchEpisodeProgress(ctx, pass.ID, seasonNumber)
	if err != nil {
		return false, err
	}
	watched := map[int]bool{}
	for _, row := range rows {
		if row.Watched {
			watched[row.EpisodeNumber] = true
		}
	}
	for _, episodeNumber := range aired {
		if !watched[episodeNumber] {
			return false, nil
		}
	}
	now := time.Now().UTC()
	pass.Status = "completed"
	pass.CompletedAt = &now
	if _, err := s.store.SaveRewatchPass(ctx, pass); err != nil {
		return false, err
	}
	if err := s.store.CreateLibraryActivity(ctx, seasonRewatchedActivity(userID, media, entry, seasonNumber)); err != nil {
		return false, err
	}
	seasonRewatches, err := s.store.CountSeasonRewatches(ctx, entry.ID, seasonNumber)
	if err != nil {
		return false, err
	}
	showRewatches, err := s.showRewatchCount(ctx, entry.ID, tmdbID)
	if err != nil {
		return false, err
	}
	if showRewatches >= seasonRewatches && seasonRewatches > 0 {
		if err := s.store.CreateLibraryActivity(ctx, showRewatchedActivity(userID, media, entry)); err != nil {
			return false, err
		}
	}
	return true, nil
}

func (s *Service) showRewatchCount(ctx context.Context, libraryEntryID string, tmdbID int) (int, error) {
	detail, err := s.catalog.MediaMetadata(ctx, "tv", tmdbID)
	if err != nil {
		return 0, nil
	}
	normalSeasons := make([]catalog.MediaSeason, 0, len(detail.Seasons))
	for _, season := range detail.Seasons {
		if season.SeasonNumber > 0 {
			normalSeasons = append(normalSeasons, season)
		}
	}
	if len(normalSeasons) == 0 {
		return 0, nil
	}
	countsBySeason, err := s.store.CountCompletedSeasonRewatchesByEntry(ctx, libraryEntryID)
	if err != nil {
		return 0, err
	}
	minCount := math.MaxInt
	for _, season := range normalSeasons {
		minCount = min(minCount, countsBySeason[season.SeasonNumber])
	}
	return minCount, nil
}

func emptyRewatchProgress(mediaType string, tmdbID int64, seasonNumber int) RewatchProgressResponse {
	return RewatchProgressResponse{MediaType: mediaType, TMDBID: tmdbID, SeasonNumber: seasonNumber, Episodes: []EpisodeProgressItem{}}
}

func (s *Service) setEpisode(ctx context.Context, libraryEntryID string, seasonNumber int, episodeNumber int, watched bool) (EpisodeProgress, bool, error) {
	now := time.Now().UTC()
	progress, ok, err := s.store.FindEpisodeProgressEntry(ctx, libraryEntryID, seasonNumber, episodeNumber)
	if err != nil {
		return EpisodeProgress{}, false, err
	}
	if !ok {
		progress = EpisodeProgress{
			LibraryEntryID: libraryEntryID,
			SeasonNumber:   seasonNumber,
			EpisodeNumber:  episodeNumber,
		}
	}
	wasWatched := progress.Watched
	progress.Watched = watched
	if watched {
		if progress.FirstWatchedAt == nil {
			progress.FirstWatchedAt = &now
		}
		progress.LastWatchedAt = &now
		if !wasWatched {
			progress.WatchCount++
		}
	}
	saved, err := s.store.SaveEpisodeProgress(ctx, progress)
	return saved, wasWatched, err
}

func (s *Service) syncSeasonProgressCounts(ctx context.Context, libraryEntryID string, seasonNumber int) (SeasonProgress, error) {
	rows, err := s.store.FindEpisodeProgress(ctx, libraryEntryID, seasonNumber)
	if err != nil {
		return SeasonProgress{}, err
	}
	watchedCount := 0
	var lastEpisode *int
	var firstWatched *time.Time
	var lastWatched *time.Time
	for _, row := range rows {
		if !row.Watched {
			continue
		}
		watchedCount++
		if lastEpisode == nil || row.EpisodeNumber > *lastEpisode {
			lastEpisode = new(row.EpisodeNumber)
		}
		if row.FirstWatchedAt != nil && (firstWatched == nil || row.FirstWatchedAt.Before(*firstWatched)) {
			firstWatched = new(*row.FirstWatchedAt)
		}
		if row.LastWatchedAt != nil && (lastWatched == nil || row.LastWatchedAt.After(*lastWatched)) {
			lastWatched = new(*row.LastWatchedAt)
		}
	}
	season, ok, err := s.store.FindSeasonProgress(ctx, libraryEntryID, seasonNumber)
	if err != nil {
		return SeasonProgress{}, err
	}
	if !ok {
		if watchedCount == 0 {
			return SeasonProgress{}, nil
		}
		season = SeasonProgress{
			LibraryEntryID: libraryEntryID,
			SeasonNumber:   seasonNumber,
			Status:         "watching",
		}
	}
	season.WatchedEpisodeCount = watchedCount
	season.LastWatchedEpisodeNumber = lastEpisode
	season.FirstWatchedAt = firstWatched
	season.LastWatchedAt = lastWatched
	if season.Status == "" && watchedCount > 0 {
		season.Status = "watching"
	}
	if season.TotalEpisodeCount != nil && watchedCount < *season.TotalEpisodeCount {
		season.Completed = false
	}
	return s.store.SaveSeasonProgress(ctx, season)
}

func (s *Service) maybeCompleteSeason(ctx context.Context, userID string, media Media, entry Entry, tmdbID int, seasonNumber int, episodes []catalog.SeasonEpisode) (bool, error) {
	if episodes == nil {
		episodes = s.seasonEpisodesOrEmpty(ctx, tmdbID, seasonNumber)
	}
	if len(episodes) == 0 {
		return false, nil
	}
	for _, episode := range episodes {
		if !isReleasedDate(episode.AirDate) {
			return false, nil
		}
	}
	season, err := s.syncSeasonProgressCounts(ctx, entry.ID, seasonNumber)
	if err != nil {
		return false, err
	}
	if season.ID == "" || season.Status == "completed" {
		return false, nil
	}
	if season.WatchedEpisodeCount < len(episodes) {
		return false, nil
	}
	previousStatus := season.Status
	season.Status = "completed"
	season.Completed = true
	season.TotalEpisodeCount = new(len(episodes))
	if season.CompletedAtOverride == nil {
		season.CompletedAtOverride = new(time.Now().UTC())
	}
	clampSeasonStartedOverrideToCompleted(&season)
	if _, err := s.store.SaveSeasonProgress(ctx, season); err != nil {
		return false, err
	}
	if err := s.store.CreateLibraryActivity(ctx, seasonStatusActivity(userID, media, entry, seasonNumber, previousStatus, "completed")); err != nil {
		return false, err
	}
	if err := s.maybeCompleteShow(ctx, userID, media, entry, tmdbID); err != nil {
		return false, err
	}
	return true, nil
}

func (s *Service) maybeCompleteShow(ctx context.Context, userID string, media Media, entry Entry, tmdbID int) error {
	if entry.Status == "completed" {
		return nil
	}
	seasons, err := s.store.FindSeasonProgressForEntry(ctx, entry.ID)
	if err != nil {
		return err
	}
	if media.Variant == "specials" {
		for _, season := range seasons {
			if season.SeasonNumber >= 0 && isSeasonComplete(season) {
				return s.completeShowEntry(ctx, userID, media, entry)
			}
		}
		return nil
	}
	detail, err := s.catalog.MediaMetadata(ctx, "tv", tmdbID)
	if err != nil {
		return nil
	}
	if !isTVEnded(detail.Status) {
		return nil
	}
	required := map[int]bool{}
	for _, season := range detail.Seasons {
		if season.SeasonNumber > 0 {
			required[season.SeasonNumber] = true
		}
	}
	if len(required) == 0 {
		return nil
	}
	for _, season := range seasons {
		if required[season.SeasonNumber] && isSeasonComplete(season) {
			delete(required, season.SeasonNumber)
		}
	}
	if len(required) > 0 {
		return nil
	}
	return s.completeShowEntry(ctx, userID, media, entry)
}

func (s *Service) completeShowEntry(ctx context.Context, userID string, media Media, entry Entry) error {
	previousStatus := entry.Status
	if err := s.store.CompleteEntry(ctx, entry.ID, time.Now().UTC()); err != nil {
		return err
	}
	return s.store.CreateLibraryActivity(ctx, libraryStatusActivity(userID, media, entry, &previousStatus, "completed"))
}

func (s *Service) silentlyCompleteEverySeason(ctx context.Context, entry Entry, tmdbID int) error {
	detail, err := s.catalog.MediaMetadata(ctx, "tv", tmdbID)
	if err != nil {
		return nil
	}
	var allItems []EpisodeBatchUpsertItem
	for _, season := range detail.Seasons {
		if season.SeasonNumber <= 0 {
			continue
		}
		for episodeNumber := 1; episodeNumber <= season.EpisodeCount; episodeNumber++ {
			allItems = append(allItems, EpisodeBatchUpsertItem{
				SeasonNumber:  season.SeasonNumber,
				EpisodeNumber: episodeNumber,
				Watched:       true,
			})
		}
	}
	if len(allItems) > 0 {
		if _, err := s.store.SaveEpisodeProgressBatch(ctx, entry.ID, allItems, time.Now().UTC()); err != nil {
			return err
		}
	}
	for _, season := range detail.Seasons {
		if season.SeasonNumber <= 0 {
			continue
		}
		if err := s.silentlyCompleteSeason(ctx, entry.ID, season); err != nil {
			return err
		}
	}
	return nil
}

func (s *Service) silentlyCompleteSeason(ctx context.Context, libraryEntryID string, season catalog.MediaSeason) error {
	now := time.Now().UTC()
	progress, err := s.syncSeasonProgressCounts(ctx, libraryEntryID, season.SeasonNumber)
	if err != nil {
		return err
	}
	if progress.ID == "" {
		progress = SeasonProgress{
			LibraryEntryID: libraryEntryID,
			SeasonNumber:   season.SeasonNumber,
		}
	}
	progress.Status = "completed"
	progress.Completed = true
	if season.EpisodeCount > 0 {
		progress.TotalEpisodeCount = new(season.EpisodeCount)
	}
	if progress.CompletedAtOverride == nil && progress.LastWatchedAt == nil {
		progress.CompletedAtOverride = &now
	}
	clampSeasonStartedOverrideToCompleted(&progress)
	_, err = s.store.SaveSeasonProgress(ctx, progress)
	return err
}

func (s *Service) silentlyCompleteSpecials(ctx context.Context, entry Entry, tmdbID int) error {
	count, err := s.silentlyMarkSeasonEpisodesWatched(ctx, entry.ID, "tv", tmdbID, 0)
	if err != nil {
		return err
	}
	now := time.Now().UTC()
	season, ok, err := s.store.FindSeasonProgress(ctx, entry.ID, 0)
	if err != nil {
		return err
	}
	if !ok {
		season = SeasonProgress{
			LibraryEntryID: entry.ID,
			SeasonNumber:   0,
		}
	}
	season.Status = "completed"
	season.Completed = true
	if count > 0 {
		season.TotalEpisodeCount = &count
	}
	if season.CompletedAtOverride == nil && season.LastWatchedAt == nil {
		season.CompletedAtOverride = &now
	}
	clampSeasonStartedOverrideToCompleted(&season)
	_, err = s.store.SaveSeasonProgress(ctx, season)
	return err
}

func (s *Service) silentlyMarkSeasonEpisodesWatched(ctx context.Context, libraryEntryID string, mediaType string, tmdbID int, seasonNumber int) (int, error) {
	episodes, err := s.catalog.SeasonEpisodes(ctx, mediaType, tmdbID, seasonNumber)
	if err != nil {
		return 0, nil
	}
	items := make([]EpisodeBatchUpsertItem, 0, len(episodes))
	for _, episode := range episodes {
		if episode.EpisodeNumber <= 0 {
			continue
		}
		items = append(items, EpisodeBatchUpsertItem{
			SeasonNumber:  seasonNumber,
			EpisodeNumber: episode.EpisodeNumber,
			Watched:       true,
		})
	}
	if len(items) > 0 {
		if _, err := s.store.SaveEpisodeProgressBatch(ctx, libraryEntryID, items, time.Now().UTC()); err != nil {
			return 0, err
		}
	}
	return len(episodes), nil
}

func (s *Service) findNextAiredEpisode(ctx context.Context, libraryEntryID string, tmdbID int, variant string) (*EpisodePosition, bool, error) {
	if variant == "specials" {
		return s.findNextAiredEpisodeInSeason(ctx, libraryEntryID, tmdbID, 0)
	}
	var seasonsProgress []SeasonProgress
	if libraryEntryID != "" {
		var err error
		seasonsProgress, err = s.store.FindSeasonProgressForEntry(ctx, libraryEntryID)
		if err != nil {
			return nil, false, err
		}
	}
	return s.findNextAiredEpisodeWithSeasons(ctx, libraryEntryID, tmdbID, variant, seasonsProgress)
}

func (s *Service) findNextAiredEpisodeWithSeasons(ctx context.Context, libraryEntryID string, tmdbID int, variant string, seasonsProgress []SeasonProgress) (*EpisodePosition, bool, error) {
	if variant == "specials" {
		return s.findNextAiredEpisodeInSeason(ctx, libraryEntryID, tmdbID, 0)
	}
	detail, err := s.catalog.MediaMetadata(ctx, "tv", tmdbID)
	if err != nil {
		return nil, false, nil
	}
	progressBySeason := make(map[int]SeasonProgress, len(seasonsProgress))
	for _, sp := range seasonsProgress {
		progressBySeason[sp.SeasonNumber] = sp
	}
	seasons := append([]catalog.MediaSeason(nil), detail.Seasons...)
	sort.Slice(seasons, func(i, j int) bool {
		return seasons[i].SeasonNumber < seasons[j].SeasonNumber
	})
	for _, season := range seasons {
		if season.SeasonNumber <= 0 {
			continue
		}
		if sp, ok := progressBySeason[season.SeasonNumber]; ok &&
			(sp.Completed || sp.Status == "completed") &&
			season.EpisodeCount > 0 &&
			sp.WatchedEpisodeCount >= season.EpisodeCount {
			continue
		}
		next, ok, err := s.findNextAiredEpisodeInSeason(ctx, libraryEntryID, tmdbID, season.SeasonNumber)
		if err != nil {
			return nil, false, err
		}
		if ok {
			return next, true, nil
		}
	}
	return nil, false, nil
}

func (s *Service) findNextAiredEpisodeInSeason(ctx context.Context, libraryEntryID string, tmdbID int, seasonNumber int) (*EpisodePosition, bool, error) {
	watched, err := s.watchedEpisodes(ctx, libraryEntryID, seasonNumber)
	if err != nil {
		return nil, false, err
	}
	episodes, err := s.catalog.SeasonEpisodes(ctx, "tv", tmdbID, seasonNumber)
	if err != nil {
		return nil, false, nil
	}
	sort.Slice(episodes, func(i, j int) bool {
		return episodes[i].EpisodeNumber < episodes[j].EpisodeNumber
	})
	for _, episode := range episodes {
		if episode.EpisodeNumber <= 0 || watched[episode.EpisodeNumber] || !isReleasedDate(episode.AirDate) {
			continue
		}
		return &EpisodePosition{SeasonNumber: seasonNumber, EpisodeNumber: episode.EpisodeNumber}, true, nil
	}
	return nil, false, nil
}

func (s *Service) resolveOrCreateMedia(ctx context.Context, mediaType string, tmdbID int64, variant string) (Media, error) {
	return ResolveOrCreateMedia(ctx, s.store, s.catalog, mediaType, tmdbID, variant)
}

// ResolveOrCreateMedia returns the stored media row, creating it (and the
// parent show for a specials variant) from catalog metadata when missing.
func ResolveOrCreateMedia(ctx context.Context, store MediaStore, source MediaCatalog, mediaType string, tmdbID int64, variant string) (Media, error) {
	if media, ok, err := store.FindMedia(ctx, mediaType, tmdbID, variant); err != nil || ok {
		return media, err
	}
	var parent *Media
	var detail catalog.MediaDetail
	var err error
	if variant == "specials" {
		if mediaType != "tv" {
			return Media{}, NewHTTPError(400, "Specials are TV-only")
		}
		parentMedia, parentErr := ResolveOrCreateMedia(ctx, store, source, mediaType, tmdbID, "main")
		if parentErr != nil {
			return Media{}, parentErr
		}
		parent = &parentMedia
		detail, err = source.SpecialsDetail(ctx, int(tmdbID))
	} else {
		detail, err = source.MediaMetadata(ctx, mediaType, int(tmdbID))
	}
	if err != nil {
		return Media{}, err
	}
	media := Media{
		MediaType:      mediaType,
		TMDBID:         tmdbID,
		Variant:        variant,
		Title:          detail.Title,
		ReleaseDate:    parseCatalogDate(detail.ReleaseDate),
		ReleaseYear:    detail.ReleaseYear,
		PosterPath:     detail.PosterPath,
		BackdropPath:   detail.BackdropPath,
		Rating10:       detail.Rating10,
		VoteCount:      detail.VoteCount,
		RuntimeMinutes: detail.Runtime,
		IsAdult:        detail.Adult,
		Genres:         detail.Genres,
	}
	if parent != nil {
		media.ParentMediaID = &parent.ID
		media.VariantSeasonNumber = new(0)
	}
	if media.Title == "" {
		media.Title = "Untitled"
	}
	return store.SaveMedia(ctx, media)
}

func emptyItem(mediaType string, tmdbID int64, variant string) ItemResponse {
	return ItemResponse{MediaType: mediaType, TMDBID: tmdbID, MediaVariant: variant}
}

func (s *Service) itemResponse(ctx context.Context, mediaType string, tmdbID int64, variant string, entry Entry) (ItemResponse, error) {
	rewatches, err := s.countRewatches(ctx, mediaType, entry.ID)
	if err != nil {
		return ItemResponse{}, err
	}
	return ItemResponse{
		MediaType:    mediaType,
		TMDBID:       tmdbID,
		Status:       stringPointer(entry.Status),
		Favorite:     entry.Favorite,
		Score:        entry.Score,
		StartedAt:    timefmt.RFC3339Pointer(entry.StartedAt),
		CompletedAt:  timefmt.RFC3339Pointer(entry.CompletedAt),
		Rewatches:    rewatches,
		MediaVariant: variant,
	}, nil
}

func (s *Service) countRewatches(ctx context.Context, mediaType string, libraryEntryID string) (int, error) {
	if mediaType == "movie" {
		return s.store.CountMovieRewatches(ctx, libraryEntryID)
	}
	seasons, err := s.store.FindSeasonProgressForEntry(ctx, libraryEntryID)
	if err != nil {
		return 0, err
	}
	completedPasses, err := s.store.CountCompletedSeasonRewatchesByEntry(ctx, libraryEntryID)
	if err != nil {
		return 0, err
	}
	total := 0
	for _, season := range seasons {
		total += season.Rewatches + completedPasses[season.SeasonNumber]
	}
	return total, nil
}

func detailResponse(entry Entry, media Media, seasons []SeasonProgress, watchedEpisodes int, movieRewatches int) LibraryItemDetailResponse {
	seasonSummaries := make([]LibrarySeasonSummary, 0, len(seasons))
	seasonRewatches := 0
	for _, season := range seasons {
		seasonRewatches += season.Rewatches
		var completedAt *string
		if isSeasonComplete(season) {
			completedAt = timefmt.RFC3339Pointer(effectiveSeasonCompletedAt(season))
		}
		seasonSummaries = append(seasonSummaries, LibrarySeasonSummary{
			SeasonNumber:        season.SeasonNumber,
			Status:              stringPointer(season.Status),
			Score:               season.Score,
			Completed:           isSeasonComplete(season),
			WatchedEpisodeCount: season.WatchedEpisodeCount,
			TotalEpisodeCount:   season.TotalEpisodeCount,
			StartedAt:           timefmt.RFC3339Pointer(effectiveSeasonStartedAt(season)),
			CompletedAt:         completedAt,
			Rewatches:           season.Rewatches,
		})
	}
	sort.Slice(seasonSummaries, func(i, j int) bool {
		return seasonSummaries[i].SeasonNumber < seasonSummaries[j].SeasonNumber
	})
	rewatches := movieRewatches
	if media.MediaType == "tv" {
		rewatches = seasonRewatches
	}
	return LibraryItemDetailResponse{
		MediaType:           media.MediaType,
		TMDBID:              media.TMDBID,
		Title:               media.Title,
		ReleaseYear:         media.ReleaseYear,
		ReleaseDate:         formatDatePointer(media.ReleaseDate),
		PosterPath:          media.PosterPath,
		BackdropPath:        media.BackdropPath,
		Rating10:            media.Rating10,
		Status:              stringPointer(entry.Status),
		Favorite:            entry.Favorite,
		Score:               entry.Score,
		StartedAt:           timefmt.RFC3339Pointer(entry.StartedAt),
		CompletedAt:         timefmt.RFC3339Pointer(entry.CompletedAt),
		LastInteractedAt:    timefmt.RFC3339Pointer(&entry.LastInteractedAt),
		Seasons:             seasonSummaries,
		WatchedEpisodeCount: watchedEpisodes,
		Rewatches:           rewatches,
		Genres:              media.Genres,
		MediaVariant:        media.Variant,
	}
}

func emptySeasonEntry(mediaType string, tmdbID int64, seasonNumber int) SeasonEntryResponse {
	return SeasonEntryResponse{MediaType: mediaType, TMDBID: tmdbID, SeasonNumber: seasonNumber}
}

func seasonEntryResponse(mediaType string, tmdbID int64, season SeasonProgress) SeasonEntryResponse {
	completed := isSeasonComplete(season)
	var completedAt *string
	if completed {
		completedAt = timefmt.RFC3339Pointer(effectiveSeasonCompletedAt(season))
	}
	return SeasonEntryResponse{
		MediaType:           mediaType,
		TMDBID:              tmdbID,
		SeasonNumber:        season.SeasonNumber,
		Status:              stringPointer(season.Status),
		Score:               season.Score,
		WatchedEpisodeCount: season.WatchedEpisodeCount,
		TotalEpisodeCount:   season.TotalEpisodeCount,
		IsCompleted:         completed,
		StartedAt:           timefmt.RFC3339Pointer(effectiveSeasonStartedAt(season)),
		CompletedAt:         completedAt,
		Rewatches:           season.Rewatches,
	}
}

func isSeasonComplete(season SeasonProgress) bool {
	if season.Status != "" {
		return season.Status == "completed"
	}
	return season.TotalEpisodeCount != nil && *season.TotalEpisodeCount > 0 && season.WatchedEpisodeCount >= *season.TotalEpisodeCount
}

func effectiveSeasonStartedAt(season SeasonProgress) *time.Time {
	if season.StartedAtOverride != nil {
		return season.StartedAtOverride
	}
	return season.FirstWatchedAt
}

func effectiveSeasonCompletedAt(season SeasonProgress) *time.Time {
	if season.CompletedAtOverride != nil {
		return season.CompletedAtOverride
	}
	return season.LastWatchedAt
}

func clampSeasonStartedOverrideToCompleted(season *SeasonProgress) {
	completedAt := effectiveSeasonCompletedAt(*season)
	if completedAt == nil {
		return
	}
	startedAt := effectiveSeasonStartedAt(*season)
	if startedAt == nil || completedAt.Before(*startedAt) {
		season.StartedAtOverride = new(*completedAt)
	}
}

// refreshMovieMediaIfStale re-fetches TMDB detail when the cached release
// date is missing or still in the future — TMDB can move a release earlier
// after the row was cached, so a future date cannot be trusted. Past cached
// dates are trusted without a fetch; a catalog failure falls back to the
// cached value.
func (s *Service) refreshMovieMediaIfStale(ctx context.Context, media Media) Media {
	if media.ReleaseDate != nil && !media.ReleaseDate.UTC().After(todayUTC()) {
		return media
	}
	detail, err := s.catalog.MediaMetadata(ctx, "movie", int(media.TMDBID))
	if err != nil {
		return media
	}
	fresh := parseCatalogDate(detail.ReleaseDate)
	if detail.PosterPath != nil {
		media.PosterPath = detail.PosterPath
	}
	if detail.BackdropPath != nil {
		media.BackdropPath = detail.BackdropPath
	}
	if strings.TrimSpace(detail.Title) != "" {
		media.Title = detail.Title
	}
	if detail.ReleaseYear != nil {
		media.ReleaseYear = detail.ReleaseYear
	}
	_ = s.store.SyncMedia(ctx, media.MediaType, media.TMDBID, media.Variant, detail)
	media.ReleaseDate = fresh
	return media
}

func canAdvanceMovie(media Media, entry Entry) bool {
	if entry.Status == "completed" || media.ReleaseDate == nil {
		return false
	}
	releaseDate := media.ReleaseDate.UTC()
	return !releaseDate.After(todayUTC())
}

func requireReleasedDate(value *string, message string) error {
	if !isReleasedDate(value) {
		return NewHTTPError(400, message)
	}
	return nil
}

func isReleasedDate(value *string) bool {
	parsed := parseCatalogDate(value)
	return parsed != nil && !parsed.After(todayUTC())
}

func parseCatalogDate(value *string) *time.Time {
	if value == nil || strings.TrimSpace(*value) == "" {
		return nil
	}
	parsed, err := time.Parse(time.DateOnly, strings.TrimSpace(*value))
	if err != nil {
		return nil
	}
	return &parsed
}

func isTVEnded(status *string) bool {
	if status == nil {
		return false
	}
	value := strings.ToLower(strings.TrimSpace(*status))
	return value == "ended" || value == "canceled"
}

func todayUTC() time.Time {
	now := time.Now().UTC()
	return time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.UTC)
}

func (s *Service) seasonEpisodesOrEmpty(ctx context.Context, tmdbID int, seasonNumber int) []catalog.SeasonEpisode {
	episodes, err := s.catalog.SeasonEpisodes(ctx, "tv", tmdbID, seasonNumber)
	if err != nil {
		return []catalog.SeasonEpisode{}
	}
	if episodes == nil {
		return []catalog.SeasonEpisode{}
	}
	return episodes
}

func isKnownUnairedEpisode(episodes []catalog.SeasonEpisode, episodeNumber int) bool {
	for _, episode := range episodes {
		if episode.EpisodeNumber == episodeNumber {
			return isUnairedEpisode(episode)
		}
	}
	return false
}

func isUnairedEpisode(episode catalog.SeasonEpisode) bool {
	if episode.AirDate == nil || strings.TrimSpace(*episode.AirDate) == "" {
		return true
	}
	parsed := parseCatalogDate(episode.AirDate)
	return parsed != nil && parsed.After(todayUTC())
}

func airedEpisodeNumbers(episodes []catalog.SeasonEpisode) []int {
	values := []int{}
	seen := map[int]bool{}
	for _, episode := range episodes {
		if episode.EpisodeNumber <= 0 || seen[episode.EpisodeNumber] || !isReleasedDate(episode.AirDate) {
			continue
		}
		seen[episode.EpisodeNumber] = true
		values = append(values, episode.EpisodeNumber)
	}
	sort.Ints(values)
	return values
}

func NormalizeMedia(mediaType string, variant string) (string, string, error) {
	return normalizeMedia(mediaType, variant)
}

func normalizeMedia(mediaType string, variant string) (string, string, error) {
	mediaType = strings.ToLower(strings.TrimSpace(mediaType))
	if mediaType != "movie" && mediaType != "tv" {
		return "", "", NewHTTPError(400, "Unsupported mediaType: "+mediaType)
	}
	variant = strings.ToLower(strings.TrimSpace(variant))
	if variant == "" {
		variant = "main"
	}
	if variant != "main" && variant != "specials" {
		return "", "", NewHTTPError(400, "Unsupported media variant")
	}
	return mediaType, variant, nil
}

func optionalMediaType(value string) (string, error) {
	value = strings.ToLower(strings.TrimSpace(value))
	if value == "" {
		return "", nil
	}
	if value != "movie" && value != "tv" {
		return "", NewHTTPError(400, "Unsupported mediaType: "+value)
	}
	return value, nil
}

func requiredMediaType(value string) (string, error) {
	value, err := optionalMediaType(value)
	if err != nil {
		return "", err
	}
	if value == "" {
		return "", NewHTTPError(400, "mediaType is required")
	}
	return value, nil
}

func normalizeSeasonTarget(mediaType string, variant string, seasonNumber int) (string, string, int, error) {
	mediaType, variant, err := normalizeMedia(mediaType, variant)
	if err != nil {
		return "", "", 0, err
	}
	if mediaType != "tv" {
		return "", "", 0, NewHTTPError(400, "Episodes/seasons are TV-only")
	}
	if variant == "specials" {
		seasonNumber = 0
	}
	return mediaType, variant, seasonNumber, nil
}

func requiredStatus(value string) (string, error) {
	status, err := requestedStatus(&value)
	if err != nil {
		return "", err
	}
	if status == "" {
		return "", NewHTTPError(400, "status is required")
	}
	return status, nil
}

func profileSortField(value string) (string, error) {
	value = strings.ToLower(strings.TrimSpace(value))
	if value == "" {
		value = "default"
	}
	switch value {
	case "default", "release", "watched", "rating":
		return value, nil
	default:
		return "", NewHTTPError(400, "Unsupported sort: "+value)
	}
}

func sortDirection(value string) (string, error) {
	value = strings.ToLower(strings.TrimSpace(value))
	if value == "" {
		value = "desc"
	}
	switch value {
	case "asc", "desc":
		return value, nil
	default:
		return "", NewHTTPError(400, "Unsupported direction: "+value)
	}
}

func requestedStatus(value *string) (string, error) {
	if value == nil || strings.TrimSpace(*value) == "" {
		return "", nil
	}
	status := strings.ToLower(strings.TrimSpace(*value))
	switch status {
	case "watching", "completed", "planning", "paused", "dropped":
		return status, nil
	default:
		return "", NewHTTPError(400, "Unsupported status: "+*value)
	}
}

func normalizeScore(score *float64) (*float64, error) {
	if score == nil {
		return nil, nil
	}
	if *score < 0 || *score > 10 {
		return nil, NewHTTPError(400, "score must be between 0 and 10")
	}
	return new(math.Round(*score*10) / 10), nil
}

type upcomingEpisode struct {
	SeasonNumber  int
	EpisodeNumber int
	AirDate       *string
}

// findUpcomingEpisodes stops at the first undated episode, since nothing after
// it can be placed in time either.
func (s *Service) findUpcomingEpisodes(ctx context.Context, tmdbID int, seasons []catalog.MediaSeason, startSeason int, startEpisode int, limit int, now time.Time) []upcomingEpisode {
	found := []upcomingEpisode{}
	for _, season := range seasons {
		if season.SeasonNumber < startSeason {
			continue
		}
		episodes, err := s.catalog.SeasonEpisodes(ctx, "tv", tmdbID, season.SeasonNumber)
		if err != nil {
			continue
		}
		for _, episode := range episodes {
			if season.SeasonNumber == startSeason && episode.EpisodeNumber < startEpisode {
				continue
			}
			if episode.AirDate == nil || strings.TrimSpace(*episode.AirDate) == "" {
				return append(found, upcomingEpisode{SeasonNumber: season.SeasonNumber, EpisodeNumber: episode.EpisodeNumber})
			}
			if !airingTimestampAfter(*episode.AirDate, now) {
				continue
			}
			found = append(found, upcomingEpisode{SeasonNumber: season.SeasonNumber, EpisodeNumber: episode.EpisodeNumber, AirDate: episode.AirDate})
			if len(found) >= limit {
				return found
			}
		}
	}
	return found
}

func lastSeasonNumber(seasons []catalog.MediaSeason) int {
	last := 0
	for _, season := range seasons {
		if season.SeasonNumber > last {
			last = season.SeasonNumber
		}
	}
	return last
}

func airingTimestampAfter(value string, now time.Time) bool {
	trimmed := strings.TrimSpace(value)
	if parsed, err := time.Parse(time.RFC3339, trimmed); err == nil {
		return parsed.UTC().After(now.UTC())
	}
	if parsed, err := time.Parse(time.DateOnly, trimmed); err == nil {
		localNow := now.In(time.Local)
		candidate := time.Date(parsed.Year(), parsed.Month(), parsed.Day(), 0, 0, 0, 0, time.Local)
		today := time.Date(localNow.Year(), localNow.Month(), localNow.Day(), 0, 0, 0, 0, time.Local)
		return candidate.After(today)
	}
	return false
}

func airingSortKey(value *string) *time.Time {
	if value == nil || strings.TrimSpace(*value) == "" {
		return nil
	}
	trimmed := strings.TrimSpace(*value)
	if parsed, err := time.Parse(time.RFC3339, trimmed); err == nil {
		return new(parsed.UTC())
	}
	if parsed, err := time.Parse(time.DateOnly, trimmed); err == nil {
		return new(time.Date(parsed.Year(), parsed.Month(), parsed.Day(), 0, 0, 0, 0, time.Local).UTC())
	}
	return nil
}

func parseTimePointer(value *string) *time.Time {
	if value == nil || strings.TrimSpace(*value) == "" {
		return nil
	}
	parsed, err := time.Parse(time.RFC3339, *value)
	if err != nil {
		return nil
	}
	return &parsed
}

func formatDatePointer(value *time.Time) *string {
	if value == nil {
		return nil
	}
	return new(value.UTC().Format(time.DateOnly))
}

func stringPointer(value string) *string {
	if value == "" {
		return nil
	}
	return &value
}

func newID() string {
	return uuid.NewV4().String()
}
