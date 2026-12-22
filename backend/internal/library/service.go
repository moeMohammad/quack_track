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

	"quacktrack/backend/internal/catalog"
)

const (
	maxCalendarEpisodesPerShow = 30
	maxConcurrentShowLookups   = 8
	maxFollowingStatuses       = 50
)

type Store interface {
	FindMedia(ctx context.Context, mediaType string, tmdbID int64, variant string) (Media, bool, error)
	FindMediaByID(ctx context.Context, mediaID string) (Media, bool, error)
	SaveMedia(ctx context.Context, media Media) (Media, error)
	UpdateMediaReleaseDate(ctx context.Context, mediaType string, tmdbID int64, variant string, releaseDate *time.Time) error
	FindEntry(ctx context.Context, userID string, mediaID string) (Entry, bool, error)
	ListEntries(ctx context.Context, userID string, status string) ([]Entry, error)
	SaveEntry(ctx context.Context, entry Entry) (Entry, error)
	DeleteEntry(ctx context.Context, userID string, mediaID string) error
	FindEpisodeProgress(ctx context.Context, libraryEntryID string, seasonNumber int) ([]EpisodeProgress, error)
	FindEpisodeProgressEntry(ctx context.Context, libraryEntryID string, seasonNumber int, episodeNumber int) (EpisodeProgress, bool, error)
	FindLastWatchedEpisode(ctx context.Context, libraryEntryID string) (EpisodeProgress, bool, error)
	CountWatchedEpisodes(ctx context.Context, libraryEntryID string) (int, error)
	SaveEpisodeProgress(ctx context.Context, progress EpisodeProgress) (EpisodeProgress, error)
	FindSeasonProgressForEntry(ctx context.Context, libraryEntryID string) ([]SeasonProgress, error)
	FindSeasonProgress(ctx context.Context, libraryEntryID string, seasonNumber int) (SeasonProgress, bool, error)
	SaveSeasonProgress(ctx context.Context, progress SeasonProgress) (SeasonProgress, error)
	SaveRewatchPass(ctx context.Context, pass RewatchPass) (RewatchPass, error)
	CountMovieRewatches(ctx context.Context, libraryEntryID string) (int, error)
	FindActiveSeasonRewatch(ctx context.Context, libraryEntryID string, seasonNumber int) (RewatchPass, bool, error)
	CountSeasonRewatches(ctx context.Context, libraryEntryID string, seasonNumber int) (int, error)
	CountShowRewatches(ctx context.Context, libraryEntryID string) (int, error)
	FindRewatchEpisodeProgress(ctx context.Context, rewatchPassID string, seasonNumber int) ([]RewatchEpisodeProgress, error)
	FindRewatchEpisodeProgressEntry(ctx context.Context, rewatchPassID string, seasonNumber int, episodeNumber int) (RewatchEpisodeProgress, bool, error)
	SaveRewatchEpisodeProgress(ctx context.Context, progress RewatchEpisodeProgress) (RewatchEpisodeProgress, error)
	CreateLibraryActivity(ctx context.Context, activity LibraryActivity) error
	// UpsertEpisodeRangeActivity atomically merges the activity into a recent
	// episode activity for the same entry/season (created at or after since),
	// or creates it as-is when none exists. merge receives the existing episode
	// numbers and returns the updated body, metadata, and first episode number.
	// Returns the body of the resulting post.
	UpsertEpisodeRangeActivity(ctx context.Context, activity LibraryActivity, since time.Time, merge func(existingEpisodes []int) (body string, metadata string, firstEpisode int)) (string, error)
	ListFollowingStatuses(ctx context.Context, viewerID string, mediaType string, tmdbID int64, variant string, limit int) ([]FollowingStatusResponse, error)
}

type Catalog interface {
	MediaDetail(context.Context, string, int) (catalog.MediaDetail, error)
	SpecialsDetail(context.Context, int) (catalog.MediaDetail, error)
	SeasonEpisodes(context.Context, string, int, int) ([]catalog.SeasonEpisode, error)
	FindByIMDbID(context.Context, string) (catalog.ExternalMatch, bool, error)
	MatchTitle(context.Context, string, string, *int) (int, bool, error)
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
	media, ok, err := s.store.FindMedia(ctx, mediaType, tmdbID, variant)
	if err != nil {
		return ItemResponse{}, err
	}
	if !ok {
		return emptyItem(mediaType, tmdbID, variant), nil
	}
	entry, ok, err := s.store.FindEntry(ctx, userID, media.ID)
	if err != nil {
		return ItemResponse{}, err
	}
	if !ok {
		return emptyItem(mediaType, tmdbID, variant), nil
	}
	return itemResponse(mediaType, tmdbID, variant, entry), nil
}

func (s *Service) ListFollowingStatusesForMedia(ctx context.Context, viewerID string, mediaType string, tmdbID int64, variant string) ([]FollowingStatusResponse, error) {
	mediaType, variant, err := normalizeMedia(mediaType, variant)
	if err != nil {
		return nil, err
	}
	items, err := s.store.ListFollowingStatuses(ctx, viewerID, mediaType, tmdbID, variant, maxFollowingStatuses)
	if err != nil {
		return nil, err
	}
	if items == nil {
		return []FollowingStatusResponse{}, nil
	}
	return items, nil
}

func (s *Service) UpsertItem(ctx context.Context, userID string, mediaType string, tmdbID int64, variant string, request UpsertItemRequest) (ItemResponse, error) {
	mediaType, variant, err := normalizeMedia(mediaType, variant)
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

	status, err := requestedStatus(request.Status)
	if err != nil {
		return ItemResponse{}, err
	}
	if status == "" {
		switch {
		case request.Score != nil && mediaType == "movie":
			status = "completed"
		case request.Score != nil && mediaType == "tv":
			if exists {
				status = existing.Status
			} else {
				status = "watching"
			}
		case exists:
			status = existing.Status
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
			ID:               newID(),
			UserID:           userID,
			MediaID:          media.ID,
			CreatedAt:        now,
			LastInteractedAt: now,
		}
	}
	entry.Status = status
	if request.Score != nil {
		rounded := math.Round(*request.Score*10) / 10
		entry.Score = &rounded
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
			value := *entry.CompletedAt
			entry.StartedAt = &value
		}
	} else {
		entry.CompletedAt = nil
	}
	entry.LastInteractedAt = now
	entry.UpdatedAt = now

	saved, err := s.store.SaveEntry(ctx, entry)
	if err != nil {
		return ItemResponse{}, err
	}
	if status == "completed" && mediaType == "tv" {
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
	return itemResponse(mediaType, tmdbID, variant, saved), nil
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
			ID:               newID(),
			UserID:           userID,
			MediaID:          media.ID,
			Status:           "planning",
			CreatedAt:        now,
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
	entry.UpdatedAt = now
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
		CreatedAt:      now,
		UpdatedAt:      now,
	})
	if err != nil {
		return RewatchPassResponse{}, err
	}
	entry.LastInteractedAt = now
	entry.UpdatedAt = now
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
		MediaType:     mediaType,
		TMDBID:        tmdbID,
		Scope:         pass.Scope,
		SeasonNumber:  pass.SeasonNumber,
		Status:        pass.Status,
		StartedAt:     formatTimePointer(&pass.StartedAt),
		CompletedAt:   formatTimePointer(pass.CompletedAt),
		Rewatches:     rewatches,
		ShowRewatches: rewatches,
	}, nil
}

func (s *Service) ListForUser(ctx context.Context, userID string, mediaType string, status string) ([]LibraryItemDetailResponse, error) {
	mediaType, err := optionalMediaType(mediaType)
	if err != nil {
		return nil, err
	}
	status, err = optionalStatus(status)
	if err != nil {
		return nil, err
	}
	if batchStore, ok := s.store.(batchLibraryStore); ok {
		rows, err := batchStore.ListEntriesWithMedia(ctx, userID, mediaType, status, false)
		if err != nil {
			return nil, err
		}
		items, err := s.enrichEntriesWithMedia(ctx, batchStore, rows)
		if err != nil {
			return nil, err
		}
		sort.SliceStable(items, func(i, j int) bool {
			return compareOptionalStrings(items[i].LastInteractedAt, items[j].LastInteractedAt, true)
		})
		return items, nil
	}
	entries, err := s.store.ListEntries(ctx, userID, status)
	if err != nil {
		return nil, err
	}
	items, err := s.detailResponses(ctx, entries, mediaType)
	if err != nil {
		return nil, err
	}
	sort.SliceStable(items, func(i, j int) bool {
		return compareOptionalStrings(items[i].LastInteractedAt, items[j].LastInteractedAt, true)
	})
	return items, nil
}

func (s *Service) CountsForUser(ctx context.Context, userID string, mediaType string) (LibraryStatusCountsResponse, error) {
	mediaType, err := requiredMediaType(mediaType)
	if err != nil {
		return LibraryStatusCountsResponse{}, err
	}
	if batchStore, ok := s.store.(batchLibraryStore); ok {
		return batchStore.CountEntriesByStatus(ctx, userID, mediaType)
	}
	entries, err := s.store.ListEntries(ctx, userID, "")
	if err != nil {
		return LibraryStatusCountsResponse{}, err
	}
	counts := LibraryStatusCountsResponse{}
	for _, entry := range entries {
		media, ok, err := s.store.FindMediaByID(ctx, entry.MediaID)
		if err != nil {
			return LibraryStatusCountsResponse{}, err
		}
		if !ok || media.MediaType != mediaType {
			continue
		}
		switch entry.Status {
		case "watching":
			counts.Watching++
		case "completed":
			counts.Completed++
		case "planning":
			counts.Planning++
		case "paused":
			counts.Paused++
		case "dropped":
			counts.Dropped++
		}
	}
	counts.All = counts.Watching + counts.Completed + counts.Planning + counts.Paused + counts.Dropped
	return counts, nil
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
	if page < 0 {
		page = 0
	}
	if size < 1 {
		size = 1
	}
	if size > 50 {
		size = 50
	}
	if batchStore, ok := s.store.(batchLibraryStore); ok {
		rows, total, err := batchStore.PageEntriesWithMedia(ctx, userID, mediaType, status, sortField, direction, size, page*size)
		if err != nil {
			return PagedResponse[LibraryItemDetailResponse]{}, err
		}
		items, err := s.enrichEntriesWithMedia(ctx, batchStore, rows)
		if err != nil {
			return PagedResponse[LibraryItemDetailResponse]{}, err
		}
		totalPages := 0
		if total > 0 {
			totalPages = int(math.Ceil(float64(total) / float64(size)))
		}
		return PagedResponse[LibraryItemDetailResponse]{
			Content:       items,
			Page:          page,
			Size:          size,
			TotalElements: total,
			TotalPages:    totalPages,
			Last:          totalPages == 0 || page+1 >= totalPages,
		}, nil
	}
	entries, err := s.store.ListEntries(ctx, userID, status)
	if err != nil {
		return PagedResponse[LibraryItemDetailResponse]{}, err
	}
	items, err := s.detailResponses(ctx, entries, mediaType)
	if err != nil {
		return PagedResponse[LibraryItemDetailResponse]{}, err
	}
	sortProfileItems(items, sortField, direction)
	total := int64(len(items))
	totalPages := 0
	if total > 0 {
		totalPages = int(math.Ceil(float64(total) / float64(size)))
	}
	offset := page * size
	if offset >= len(items) {
		items = []LibraryItemDetailResponse{}
	} else {
		end := min(offset+size, len(items))
		items = items[offset:end]
	}
	return PagedResponse[LibraryItemDetailResponse]{
		Content:       items,
		Page:          page,
		Size:          size,
		TotalElements: total,
		TotalPages:    totalPages,
		Last:          totalPages == 0 || page+1 >= totalPages,
	}, nil
}

func (s *Service) GetSeasonRewatch(ctx context.Context, userID string, mediaType string, tmdbID int64, seasonNumber int, variant string) (RewatchProgressResponse, error) {
	mediaType, variant, err := normalizeMedia(mediaType, variant)
	if err != nil {
		return RewatchProgressResponse{}, err
	}
	if mediaType != "tv" {
		return RewatchProgressResponse{}, NewHTTPError(400, "Episodes/seasons are TV-only")
	}
	effectiveSeasonNumber := normalizeSeasonForVariant(variant, seasonNumber)
	media, ok, err := s.store.FindMedia(ctx, mediaType, tmdbID, variant)
	if err != nil {
		return RewatchProgressResponse{}, err
	}
	if !ok {
		return emptyRewatchProgress(mediaType, tmdbID, effectiveSeasonNumber), nil
	}
	entry, ok, err := s.store.FindEntry(ctx, userID, media.ID)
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
	seasonRewatches, showRewatches, err := s.rewatchCounts(ctx, entry.ID, effectiveSeasonNumber, int(tmdbID))
	if err != nil {
		return RewatchProgressResponse{}, err
	}
	if !ok {
		response := emptyRewatchProgress(mediaType, tmdbID, effectiveSeasonNumber)
		response.SeasonRewatches = seasonRewatches
		response.ShowRewatches = showRewatches
		return response, nil
	}
	return s.rewatchProgressResponse(ctx, mediaType, tmdbID, effectiveSeasonNumber, pass, seasonRewatches, showRewatches)
}

func (s *Service) StartSeasonRewatch(ctx context.Context, userID string, mediaType string, tmdbID int64, seasonNumber int, variant string) (RewatchProgressResponse, error) {
	mediaType, variant, err := normalizeMedia(mediaType, variant)
	if err != nil {
		return RewatchProgressResponse{}, err
	}
	if mediaType != "tv" {
		return RewatchProgressResponse{}, NewHTTPError(400, "Episodes/seasons are TV-only")
	}
	effectiveSeasonNumber := normalizeSeasonForVariant(variant, seasonNumber)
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
			CreatedAt:      now,
			UpdatedAt:      now,
		})
		if err != nil {
			return RewatchProgressResponse{}, err
		}
	}
	entry.LastInteractedAt = time.Now().UTC()
	entry.UpdatedAt = entry.LastInteractedAt
	if _, err := s.store.SaveEntry(ctx, entry); err != nil {
		return RewatchProgressResponse{}, err
	}
	seasonRewatches, showRewatches, err := s.rewatchCounts(ctx, entry.ID, effectiveSeasonNumber, int(tmdbID))
	if err != nil {
		return RewatchProgressResponse{}, err
	}
	return s.rewatchProgressResponse(ctx, mediaType, tmdbID, effectiveSeasonNumber, pass, seasonRewatches, showRewatches)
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
		if _, err := s.createEpisodeRangeActivity(ctx, userID, media, entry, "episode_rewatched", "Rewatched", effectiveSeasonNumber, []int{episodeNumber}); err != nil {
			return RewatchEpisodeProgressEntry{}, err
		}
		passCompleted, err = s.maybeCompleteSeasonRewatch(ctx, userID, media, entry, pass, int(tmdbID), effectiveSeasonNumber)
		if err != nil {
			return RewatchEpisodeProgressEntry{}, err
		}
	}
	seasonRewatches, showRewatches, err := s.rewatchCounts(ctx, entry.ID, effectiveSeasonNumber, int(tmdbID))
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
		ShowRewatches:   showRewatches,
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
		batchItems = append(batchItems, RewatchEpisodeBatchUpsertItem{
			EpisodeNumber: change.EpisodeNumber,
			Watched:       change.Watched,
		})
		accepted = append(accepted, RewatchEpisodeProgressEntry{
			MediaType:       mediaType,
			TMDBID:          tmdbID,
			SeasonNumber:    effectiveSeasonNumber,
			EpisodeNumber:   change.EpisodeNumber,
			Watched:         change.Watched,
			PassCompleted:   false,
			SeasonRewatches: 0,
			ShowRewatches:   0,
		})
	}
	if len(batchItems) > 0 {
		if batchStore, ok := s.store.(batchLibraryStore); ok {
			newlyWatched, err = batchStore.SaveRewatchEpisodeProgressBatch(ctx, pass.ID, effectiveSeasonNumber, batchItems, time.Now().UTC())
			if err != nil {
				return RewatchEpisodeProgressBatchResponse{}, err
			}
		} else {
			for _, item := range batchItems {
				_, wasWatched, err := s.setRewatchEpisode(ctx, pass.ID, effectiveSeasonNumber, item.EpisodeNumber, item.Watched)
				if err != nil {
					return RewatchEpisodeProgressBatchResponse{}, err
				}
				if item.Watched && !wasWatched {
					newlyWatched = append(newlyWatched, item.EpisodeNumber)
				}
			}
		}
	}
	var activitySummary *string
	if len(newlyWatched) > 0 {
		activitySummary, err = s.createEpisodeRangeActivity(ctx, userID, media, entry, "episode_rewatched", "Rewatched", effectiveSeasonNumber, newlyWatched)
		if err != nil {
			return RewatchEpisodeProgressBatchResponse{}, err
		}
	}
	passCompleted := false
	if len(newlyWatched) > 0 {
		passCompleted, err = s.maybeCompleteSeasonRewatch(ctx, userID, media, entry, pass, int(tmdbID), effectiveSeasonNumber)
		if err != nil {
			return RewatchEpisodeProgressBatchResponse{}, err
		}
	}
	seasonRewatches, showRewatches, err := s.rewatchCounts(ctx, entry.ID, effectiveSeasonNumber, int(tmdbID))
	if err != nil {
		return RewatchEpisodeProgressBatchResponse{}, err
	}
	for i := range accepted {
		accepted[i].PassCompleted = passCompleted
		accepted[i].SeasonRewatches = seasonRewatches
		accepted[i].ShowRewatches = showRewatches
	}
	return RewatchEpisodeProgressBatchResponse{
		MediaType:              mediaType,
		TMDBID:                 tmdbID,
		SeasonNumber:           effectiveSeasonNumber,
		Accepted:               accepted,
		RejectedEpisodeNumbers: rejected,
		PassCompleted:          passCompleted,
		SeasonRewatches:        seasonRewatches,
		ShowRewatches:          showRewatches,
		ActivitySummary:        activitySummary,
	}, nil
}

func (s *Service) GetEpisodeProgress(ctx context.Context, userID string, mediaType string, tmdbID int64, seasonNumber int, variant string) (EpisodeProgressResponse, error) {
	mediaType, variant, err := normalizeMedia(mediaType, variant)
	if err != nil {
		return EpisodeProgressResponse{}, err
	}
	if mediaType != "tv" {
		return EpisodeProgressResponse{}, NewHTTPError(400, "Episodes/seasons are TV-only")
	}
	effectiveSeasonNumber := normalizeSeasonForVariant(variant, seasonNumber)
	media, ok, err := s.store.FindMedia(ctx, mediaType, tmdbID, variant)
	if err != nil {
		return EpisodeProgressResponse{}, err
	}
	if !ok {
		return EpisodeProgressResponse{MediaType: mediaType, TMDBID: tmdbID, SeasonNumber: effectiveSeasonNumber, Episodes: []EpisodeProgressItem{}}, nil
	}
	entry, ok, err := s.store.FindEntry(ctx, userID, media.ID)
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
	mediaType, variant, err := normalizeMedia(mediaType, variant)
	if err != nil {
		return EpisodeProgressEntry{}, err
	}
	if mediaType != "tv" {
		return EpisodeProgressEntry{}, NewHTTPError(400, "Episodes/seasons are TV-only")
	}
	if episodeNumber <= 0 {
		return EpisodeProgressEntry{}, NewHTTPError(400, "Invalid episode number")
	}
	effectiveSeasonNumber := normalizeSeasonForVariant(variant, seasonNumber)
	if request.Watched {
		if err := s.requireEpisodeAired(ctx, int(tmdbID), effectiveSeasonNumber, episodeNumber); err != nil {
			return EpisodeProgressEntry{}, err
		}
	}
	media, err := s.resolveOrCreateMedia(ctx, mediaType, tmdbID, variant)
	if err != nil {
		return EpisodeProgressEntry{}, err
	}
	entry, err := s.ensureWatchingEntry(ctx, userID, media)
	if err != nil {
		return EpisodeProgressEntry{}, err
	}
	_, wasWatched, err := s.setEpisode(ctx, entry.ID, effectiveSeasonNumber, episodeNumber, request.Watched)
	if err != nil {
		return EpisodeProgressEntry{}, err
	}
	if request.Watched && !wasWatched {
		if err := s.promoteSeasonToWatching(ctx, entry.ID, effectiveSeasonNumber); err != nil {
			return EpisodeProgressEntry{}, err
		}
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
			if _, err := s.createEpisodeRangeActivity(ctx, userID, media, entry, "episode_watched", "Watched", effectiveSeasonNumber, []int{episodeNumber}); err != nil {
				return EpisodeProgressEntry{}, err
			}
		}
	}
	return EpisodeProgressEntry{MediaType: mediaType, TMDBID: tmdbID, SeasonNumber: effectiveSeasonNumber, EpisodeNumber: episodeNumber, Watched: request.Watched}, nil
}

func (s *Service) SetEpisodeWatchedBatch(ctx context.Context, userID string, mediaType string, tmdbID int64, seasonNumber int, variant string, request EpisodeProgressBatchRequest) (EpisodeProgressBatchResponse, error) {
	mediaType, variant, err := normalizeMedia(mediaType, variant)
	if err != nil {
		return EpisodeProgressBatchResponse{}, err
	}
	if mediaType != "tv" {
		return EpisodeProgressBatchResponse{}, NewHTTPError(400, "Episodes/seasons are TV-only")
	}
	effectiveSeasonNumber := normalizeSeasonForVariant(variant, seasonNumber)
	episodes := s.seasonEpisodesOrEmpty(ctx, int(tmdbID), effectiveSeasonNumber)
	media, err := s.resolveOrCreateMedia(ctx, mediaType, tmdbID, variant)
	if err != nil {
		return EpisodeProgressBatchResponse{}, err
	}
	entry, err := s.ensureWatchingEntry(ctx, userID, media)
	if err != nil {
		return EpisodeProgressBatchResponse{}, err
	}
	accepted := make([]EpisodeProgressEntry, 0, len(request.Changes))
	rejected := []int{}
	seen := map[int]bool{}
	newlyWatched := []int{}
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
		batchItems = append(batchItems, EpisodeBatchUpsertItem{
			SeasonNumber:  effectiveSeasonNumber,
			EpisodeNumber: change.EpisodeNumber,
			Watched:       change.Watched,
		})
		accepted = append(accepted, EpisodeProgressEntry{MediaType: mediaType, TMDBID: tmdbID, SeasonNumber: effectiveSeasonNumber, EpisodeNumber: change.EpisodeNumber, Watched: change.Watched})
	}
	if len(batchItems) > 0 {
		if batchStore, ok := s.store.(batchLibraryStore); ok {
			newlyWatched, err = batchStore.SaveEpisodeProgressBatch(ctx, entry.ID, batchItems, time.Now().UTC())
			if err != nil {
				return EpisodeProgressBatchResponse{}, err
			}
		} else {
			for _, item := range batchItems {
				_, wasWatched, err := s.setEpisode(ctx, entry.ID, item.SeasonNumber, item.EpisodeNumber, item.Watched)
				if err != nil {
					return EpisodeProgressBatchResponse{}, err
				}
				if item.Watched && !wasWatched {
					newlyWatched = append(newlyWatched, item.EpisodeNumber)
				}
			}
		}
	}
	if len(newlyWatched) > 0 {
		if err := s.promoteSeasonToWatching(ctx, entry.ID, effectiveSeasonNumber); err != nil {
			return EpisodeProgressBatchResponse{}, err
		}
	}
	if _, err := s.syncSeasonProgressCounts(ctx, entry.ID, effectiveSeasonNumber); err != nil {
		return EpisodeProgressBatchResponse{}, err
	}
	var activitySummary *string
	if len(newlyWatched) > 0 {
		activitySummary, err = s.createEpisodeRangeActivity(ctx, userID, media, entry, "episode_watched", "Watched", effectiveSeasonNumber, newlyWatched)
		if err != nil {
			return EpisodeProgressBatchResponse{}, err
		}
	}
	seasonCompleted := false
	if len(newlyWatched) > 0 {
		seasonCompleted, err = s.maybeCompleteSeason(ctx, userID, media, entry, int(tmdbID), effectiveSeasonNumber, episodes)
		if err != nil {
			return EpisodeProgressBatchResponse{}, err
		}
	}
	return EpisodeProgressBatchResponse{
		MediaType:              mediaType,
		TMDBID:                 tmdbID,
		SeasonNumber:           effectiveSeasonNumber,
		Accepted:               accepted,
		RejectedEpisodeNumbers: rejected,
		SeasonCompleted:        seasonCompleted,
		ActivitySummary:        activitySummary,
	}, nil
}

func (s *Service) GetSeasonEntry(ctx context.Context, userID string, mediaType string, tmdbID int64, seasonNumber int, variant string) (SeasonEntryResponse, error) {
	mediaType, variant, err := normalizeMedia(mediaType, variant)
	if err != nil {
		return SeasonEntryResponse{}, err
	}
	if mediaType != "tv" {
		return SeasonEntryResponse{}, NewHTTPError(400, "Episodes/seasons are TV-only")
	}
	effectiveSeasonNumber := normalizeSeasonForVariant(variant, seasonNumber)
	media, ok, err := s.store.FindMedia(ctx, mediaType, tmdbID, variant)
	if err != nil {
		return SeasonEntryResponse{}, err
	}
	if !ok {
		return emptySeasonEntry(mediaType, tmdbID, effectiveSeasonNumber), nil
	}
	entry, ok, err := s.store.FindEntry(ctx, userID, media.ID)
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
	mediaType, variant, err := normalizeMedia(mediaType, variant)
	if err != nil {
		return SeasonEntryResponse{}, err
	}
	if mediaType != "tv" {
		return SeasonEntryResponse{}, NewHTTPError(400, "Episodes/seasons are TV-only")
	}
	status, err := requestedStatus(request.Status)
	if err != nil {
		return SeasonEntryResponse{}, err
	}
	effectiveSeasonNumber := normalizeSeasonForVariant(variant, seasonNumber)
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
			CreatedAt:        now,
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
			CreatedAt:      now,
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
	case "watching":
		entry.Status = "watching"
		if entry.StartedAt == nil {
			entry.StartedAt = &now
		}
		entry.CompletedAt = nil
	case "paused", "dropped":
		entry.Status = status
		if entry.StartedAt == nil {
			entry.StartedAt = &now
		}
		entry.CompletedAt = nil
	}
	entry.LastInteractedAt = now
	entry.UpdatedAt = now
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
	if request.Score != nil {
		rounded := math.Round(*request.Score*10) / 10
		season.Score = &rounded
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
	season.UpdatedAt = now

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
		saved.UpdatedAt = time.Now().UTC()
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
		Body:           capitalize(libraryStatusBody(media, newStatus)),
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
		Body:           capitalize(seasonStatusBody(media, seasonNumber, newStatus)),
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

func (s *Service) createEpisodeRangeActivity(ctx context.Context, userID string, media Media, entry Entry, activityType string, action string, seasonNumber int, episodeNumbers []int) (*string, error) {
	normalized := normalizeEpisodeNumbers(episodeNumbers)
	if len(normalized) == 0 {
		return nil, nil
	}
	firstEpisode := normalized[0]
	activity := LibraryActivity{
		ActorID:        userID,
		ActivityType:   activityType,
		MediaID:        media.ID,
		LibraryEntryID: entry.ID,
		Body:           episodeRangeBody(action, media, seasonNumber, normalized),
		Metadata:       episodeRangeMetadata(seasonNumber, normalized),
		SeasonNumber:   &seasonNumber,
		EpisodeNumber:  &firstEpisode,
	}
	since := time.Now().UTC().Add(-2 * time.Minute)
	body, err := s.store.UpsertEpisodeRangeActivity(ctx, activity, since, func(existing []int) (string, string, int) {
		merged := normalizeEpisodeNumbers(append(existing, normalized...))
		return episodeRangeBody(action, media, seasonNumber, merged), episodeRangeMetadata(seasonNumber, merged), merged[0]
	})
	if err != nil {
		return nil, err
	}
	return &body, nil
}

func libraryStatusBody(media Media, status string) string {
	switch status {
	case "watching":
		return "started watching " + media.Title
	case "completed":
		if media.MediaType == "movie" {
			return "watched " + media.Title
		}
		return "completed " + media.Title
	case "planning":
		return "plans to watch " + media.Title
	case "paused":
		return "paused " + media.Title
	case "dropped":
		return "dropped " + media.Title
	default:
		return status + " " + media.Title
	}
}

func seasonStatusBody(media Media, seasonNumber int, status string) string {
	switch status {
	case "watching":
		return "started watching Season " + strconv.Itoa(seasonNumber) + " of " + media.Title
	case "completed":
		return "completed Season " + strconv.Itoa(seasonNumber) + " of " + media.Title
	case "planning":
		return "plans to watch " + media.Title + " Season " + strconv.Itoa(seasonNumber)
	case "paused":
		return "paused Season " + strconv.Itoa(seasonNumber) + " of " + media.Title
	case "dropped":
		return "dropped Season " + strconv.Itoa(seasonNumber) + " of " + media.Title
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
	return action + " Season " + strconv.Itoa(seasonNumber) + " " + episodeLabel + " of " + media.Title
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

func episodeNumbersFromMetadata(metadata string, fallback *int) []int {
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

func capitalize(value string) string {
	if value == "" {
		return value
	}
	return strings.ToUpper(value[:1]) + value[1:]
}

func (s *Service) PeekNextEpisode(ctx context.Context, userID string, mediaType string, tmdbID int64, variant string) (NextEpisodeInfoResponse, error) {
	mediaType, variant, err := normalizeMedia(mediaType, variant)
	if err != nil {
		return NextEpisodeInfoResponse{}, err
	}
	media, ok, err := s.store.FindMedia(ctx, mediaType, tmdbID, variant)
	if err != nil {
		return NextEpisodeInfoResponse{}, err
	}
	if !ok {
		return NextEpisodeInfoResponse{}, nil
	}
	entry, ok, err := s.store.FindEntry(ctx, userID, media.ID)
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

	next, ok, err := s.findNextAiredEpisode(ctx, entry.ID, int(tmdbID), variant)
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
	var nextEpisode *EpisodePosition
	if ok && next != nil {
		nextEpisode = next
	}
	return NextEpisodeInfoResponse{CanAdvance: nextEpisode != nil, NextEpisode: nextEpisode, LastWatched: lastWatched}, nil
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
	entry, err := s.ensureWatchingEntry(ctx, userID, media)
	if err != nil {
		return EpisodeProgressEntry{}, false, err
	}
	next, ok, err := s.findNextAiredEpisode(ctx, entry.ID, int(tmdbID), variant)
	if err != nil {
		return EpisodeProgressEntry{}, false, err
	}
	if !ok || next == nil {
		return EpisodeProgressEntry{}, false, nil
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
			if _, err := s.createEpisodeRangeActivity(ctx, userID, media, entry, "episode_watched", "Watched", next.SeasonNumber, []int{next.EpisodeNumber}); err != nil {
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
	var shows []Media
	if batchStore, ok := s.store.(batchLibraryStore); ok {
		var err error
		shows, err = batchStore.ListWatchingTVMedia(ctx, userID)
		if err != nil {
			return nil, err
		}
	} else {
		entries, err := s.store.ListEntries(ctx, userID, "watching")
		if err != nil {
			return nil, err
		}
		shows = []Media{}
		for _, entry := range entries {
			media, ok, err := s.store.FindMediaByID(ctx, entry.MediaID)
			if err != nil {
				return nil, err
			}
			if ok && media.MediaType == "tv" {
				shows = append(shows, media)
			}
		}
	}
	now := time.Now().UTC()
	perShow := make([][]AiringSoonResponse, len(shows))
	// An import can leave hundreds of watched shows, and each one needs TMDB
	// calls, so looking them up one at a time would stall the Home page.
	slots := make(chan struct{}, maxConcurrentShowLookups)
	var workers sync.WaitGroup
	for index, media := range shows {
		workers.Add(1)
		go func() {
			defer workers.Done()
			slots <- struct{}{}
			defer func() { <-slots }()
			perShow[index] = s.upcomingForShow(ctx, media, limit, now)
		}()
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
	detail, err := s.mediaMetadata(ctx, "tv", int(media.TMDBID))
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
			ID:               newID(),
			UserID:           userID,
			MediaID:          media.ID,
			Status:           "watching",
			StartedAt:        &now,
			CreatedAt:        now,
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
	entry.UpdatedAt = now
	return s.store.SaveEntry(ctx, entry)
}

func (s *Service) promoteSeasonToWatching(ctx context.Context, libraryEntryID string, seasonNumber int) error {
	now := time.Now().UTC()
	season, ok, err := s.store.FindSeasonProgress(ctx, libraryEntryID, seasonNumber)
	if err != nil {
		return err
	}
	if !ok {
		season = SeasonProgress{
			ID:             newID(),
			LibraryEntryID: libraryEntryID,
			SeasonNumber:   seasonNumber,
			CreatedAt:      now,
		}
	}
	if season.Status == "watching" && !season.Completed {
		return nil
	}
	season.Status = "watching"
	season.Completed = false
	season.UpdatedAt = now
	_, err = s.store.SaveSeasonProgress(ctx, season)
	return err
}

func (s *Service) requireCompletedSeason(ctx context.Context, libraryEntryID string, seasonNumber int) error {
	season, ok, err := s.store.FindSeasonProgress(ctx, libraryEntryID, seasonNumber)
	if err != nil {
		return err
	}
	if !ok || !isSeasonComplete(season) {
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
		parsed, err := time.Parse(time.DateOnly, strings.TrimSpace(*episode.AirDate))
		if err != nil {
			return nil
		}
		today := time.Now().UTC()
		todayDate := time.Date(today.Year(), today.Month(), today.Day(), 0, 0, 0, 0, time.UTC)
		if parsed.After(todayDate) {
			return NewHTTPError(400, "This episode has not aired yet")
		}
		return nil
	}
	return nil
}

func (s *Service) requireFullyReleased(ctx context.Context, mediaType string, tmdbID int) error {
	detail, err := s.mediaMetadata(ctx, mediaType, tmdbID)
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
		detail, err := s.mediaMetadata(ctx, mediaType, tmdbID)
		if err != nil {
			return err
		}
		return requireReleasedDate(detail.ReleaseDate, "Cannot rate this movie before it has been released")
	}
	if variant == "specials" {
		return s.requireSeasonRateable(ctx, tmdbID, 0, variant, "Cannot rate these specials before they have premiered")
	}
	detail, err := s.mediaMetadata(ctx, mediaType, tmdbID)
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
		detail, err = s.mediaMetadata(ctx, "tv", tmdbID)
	}
	if err != nil {
		return err
	}
	for _, season := range detail.Seasons {
		if season.SeasonNumber == seasonNumber && hasCatalogDate(season.AirDate) {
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
	today := todayUTC()
	for _, episode := range episodes {
		if episode.AirDate == nil || strings.TrimSpace(*episode.AirDate) == "" {
			return NewHTTPError(400, "Cannot complete this season - some episodes have no air date yet")
		}
		parsed, err := time.Parse(time.DateOnly, strings.TrimSpace(*episode.AirDate))
		if err != nil {
			continue
		}
		if parsed.After(today) {
			return NewHTTPError(400, "Cannot complete this season until all episodes have aired")
		}
	}
	return nil
}

func (s *Service) activeRewatchPass(ctx context.Context, userID string, mediaType string, tmdbID int64, seasonNumber int, variant string) (string, int, Media, RewatchPass, Entry, error) {
	mediaType, variant, err := normalizeMedia(mediaType, variant)
	if err != nil {
		return "", 0, Media{}, RewatchPass{}, Entry{}, err
	}
	if mediaType != "tv" {
		return "", 0, Media{}, RewatchPass{}, Entry{}, NewHTTPError(400, "Episodes/seasons are TV-only")
	}
	effectiveSeasonNumber := normalizeSeasonForVariant(variant, seasonNumber)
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
	entry.UpdatedAt = now
	if _, err := s.store.SaveEntry(ctx, entry); err != nil {
		return "", 0, Media{}, RewatchPass{}, Entry{}, err
	}
	return mediaType, effectiveSeasonNumber, media, pass, entry, nil
}

func (s *Service) rewatchProgressResponse(ctx context.Context, mediaType string, tmdbID int64, seasonNumber int, pass RewatchPass, seasonRewatches int, showRewatches int) (RewatchProgressResponse, error) {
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
		StartedAt:       formatTimePointer(&pass.StartedAt),
		CompletedAt:     formatTimePointer(pass.CompletedAt),
		SeasonRewatches: seasonRewatches,
		ShowRewatches:   showRewatches,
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
			ID:            newID(),
			RewatchPassID: rewatchPassID,
			SeasonNumber:  seasonNumber,
			EpisodeNumber: episodeNumber,
			CreatedAt:     now,
		}
	}
	wasWatched := progress.Watched
	progress.Watched = watched
	if watched {
		progress.WatchedAt = &now
	} else {
		progress.WatchedAt = nil
	}
	progress.UpdatedAt = now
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
	pass.UpdatedAt = now
	if _, err := s.store.SaveRewatchPass(ctx, pass); err != nil {
		return false, err
	}
	if err := s.store.CreateLibraryActivity(ctx, seasonRewatchedActivity(userID, media, entry, seasonNumber)); err != nil {
		return false, err
	}
	seasonRewatches, showRewatches, err := s.rewatchCounts(ctx, entry.ID, seasonNumber, tmdbID)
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

func (s *Service) rewatchCounts(ctx context.Context, libraryEntryID string, seasonNumber int, tmdbID int) (int, int, error) {
	seasonRewatches, err := s.store.CountSeasonRewatches(ctx, libraryEntryID, seasonNumber)
	if err != nil {
		return 0, 0, err
	}
	showRewatches, err := s.showRewatchCount(ctx, libraryEntryID, tmdbID)
	if err != nil {
		return 0, 0, err
	}
	return seasonRewatches, showRewatches, nil
}

func (s *Service) showRewatchCount(ctx context.Context, libraryEntryID string, tmdbID int) (int, error) {
	detail, err := s.mediaMetadata(ctx, "tv", tmdbID)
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
	if batchStore, ok := s.store.(batchLibraryStore); ok {
		countsBySeason, err := batchStore.CountCompletedSeasonRewatchesByEntry(ctx, libraryEntryID)
		if err != nil {
			return 0, err
		}
		minCount := int(^uint(0) >> 1)
		for _, season := range normalSeasons {
			count := countsBySeason[season.SeasonNumber]
			if count < minCount {
				minCount = count
			}
		}
		if minCount == int(^uint(0)>>1) {
			return 0, nil
		}
		return minCount, nil
	}
	minCount := int(^uint(0) >> 1)
	for _, season := range normalSeasons {
		count, err := s.store.CountSeasonRewatches(ctx, libraryEntryID, season.SeasonNumber)
		if err != nil {
			return 0, err
		}
		if count < minCount {
			minCount = count
		}
	}
	if minCount == int(^uint(0)>>1) {
		return 0, nil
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
			ID:             newID(),
			LibraryEntryID: libraryEntryID,
			SeasonNumber:   seasonNumber,
			EpisodeNumber:  episodeNumber,
			CreatedAt:      now,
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
	progress.UpdatedAt = now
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
			value := row.EpisodeNumber
			lastEpisode = &value
		}
		if row.FirstWatchedAt != nil && (firstWatched == nil || row.FirstWatchedAt.Before(*firstWatched)) {
			value := *row.FirstWatchedAt
			firstWatched = &value
		}
		if row.LastWatchedAt != nil && (lastWatched == nil || row.LastWatchedAt.After(*lastWatched)) {
			value := *row.LastWatchedAt
			lastWatched = &value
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
		now := time.Now().UTC()
		season = SeasonProgress{
			ID:             newID(),
			LibraryEntryID: libraryEntryID,
			SeasonNumber:   seasonNumber,
			Status:         "watching",
			CreatedAt:      now,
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
	season.UpdatedAt = time.Now().UTC()
	return s.store.SaveSeasonProgress(ctx, season)
}

func (s *Service) maybeCompleteSeason(ctx context.Context, userID string, media Media, entry Entry, tmdbID int, seasonNumber int, episodes []catalog.SeasonEpisode) (bool, error) {
	if episodes == nil {
		episodes = s.seasonEpisodesOrEmpty(ctx, tmdbID, seasonNumber)
	}
	if len(episodes) == 0 {
		return false, nil
	}
	today := time.Now().UTC()
	for _, episode := range episodes {
		if !hasAired(episode.AirDate, today) {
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
	total := len(episodes)
	season.Status = "completed"
	season.Completed = true
	season.TotalEpisodeCount = &total
	if season.CompletedAtOverride == nil {
		now := time.Now().UTC()
		season.CompletedAtOverride = &now
	}
	clampSeasonStartedOverrideToCompleted(&season)
	season.UpdatedAt = time.Now().UTC()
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
	detail, err := s.mediaMetadata(ctx, "tv", tmdbID)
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
	now := time.Now().UTC()
	entry.Status = "completed"
	if entry.CompletedAt == nil {
		entry.CompletedAt = &now
	}
	entry.LastInteractedAt = now
	entry.UpdatedAt = now
	saved, err := s.store.SaveEntry(ctx, entry)
	if err != nil {
		return err
	}
	return s.store.CreateLibraryActivity(ctx, libraryStatusActivity(userID, media, saved, &previousStatus, "completed"))
}

func (s *Service) silentlyCompleteEverySeason(ctx context.Context, entry Entry, tmdbID int) error {
	detail, err := s.mediaMetadata(ctx, "tv", tmdbID)
	if err != nil {
		return nil
	}
	if batchStore, ok := s.store.(batchLibraryStore); ok {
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
			if _, err := batchStore.SaveEpisodeProgressBatch(ctx, entry.ID, allItems, time.Now().UTC()); err != nil {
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
	for _, season := range detail.Seasons {
		if season.SeasonNumber <= 0 {
			continue
		}
		for episodeNumber := 1; episodeNumber <= season.EpisodeCount; episodeNumber++ {
			if _, _, err := s.setEpisode(ctx, entry.ID, season.SeasonNumber, episodeNumber, true); err != nil {
				return err
			}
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
			ID:             newID(),
			LibraryEntryID: libraryEntryID,
			SeasonNumber:   season.SeasonNumber,
			CreatedAt:      now,
		}
	}
	progress.Status = "completed"
	progress.Completed = true
	total := season.EpisodeCount
	if total > 0 {
		progress.TotalEpisodeCount = &total
	}
	if progress.CompletedAtOverride == nil && progress.LastWatchedAt == nil {
		progress.CompletedAtOverride = &now
	}
	clampSeasonStartedOverrideToCompleted(&progress)
	progress.UpdatedAt = now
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
			ID:             newID(),
			LibraryEntryID: entry.ID,
			SeasonNumber:   0,
			CreatedAt:      now,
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
	season.UpdatedAt = now
	_, err = s.store.SaveSeasonProgress(ctx, season)
	return err
}

func (s *Service) silentlyMarkSeasonEpisodesWatched(ctx context.Context, libraryEntryID string, mediaType string, tmdbID int, seasonNumber int) (int, error) {
	episodes, err := s.catalog.SeasonEpisodes(ctx, mediaType, tmdbID, seasonNumber)
	if err != nil {
		return 0, nil
	}
	if batchStore, ok := s.store.(batchLibraryStore); ok {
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
			if _, err := batchStore.SaveEpisodeProgressBatch(ctx, libraryEntryID, items, time.Now().UTC()); err != nil {
				return 0, err
			}
		}
		return len(episodes), nil
	}
	for _, episode := range episodes {
		if episode.EpisodeNumber <= 0 {
			continue
		}
		if _, _, err := s.setEpisode(ctx, libraryEntryID, seasonNumber, episode.EpisodeNumber, true); err != nil {
			return 0, err
		}
	}
	return len(episodes), nil
}

func (s *Service) findNextAiredEpisode(ctx context.Context, libraryEntryID string, tmdbID int, variant string) (*EpisodePosition, bool, error) {
	if variant == "specials" {
		return s.findNextAiredEpisodeInSeason(ctx, libraryEntryID, tmdbID, 0)
	}
	seasonsProgress, err := s.store.FindSeasonProgressForEntry(ctx, libraryEntryID)
	if err != nil {
		return nil, false, err
	}
	return s.findNextAiredEpisodeWithSeasons(ctx, libraryEntryID, tmdbID, variant, seasonsProgress)
}

func (s *Service) findNextAiredEpisodeWithSeasons(ctx context.Context, libraryEntryID string, tmdbID int, variant string, seasonsProgress []SeasonProgress) (*EpisodePosition, bool, error) {
	if variant == "specials" {
		return s.findNextAiredEpisodeInSeason(ctx, libraryEntryID, tmdbID, 0)
	}
	detail, err := s.mediaMetadata(ctx, "tv", tmdbID)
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
	progress, err := s.store.FindEpisodeProgress(ctx, libraryEntryID, seasonNumber)
	if err != nil {
		return nil, false, err
	}
	watched := map[int]bool{}
	for _, row := range progress {
		if row.Watched {
			watched[row.EpisodeNumber] = true
		}
	}
	episodes, err := s.catalog.SeasonEpisodes(ctx, "tv", tmdbID, seasonNumber)
	if err != nil {
		return nil, false, nil
	}
	sort.Slice(episodes, func(i, j int) bool {
		return episodes[i].EpisodeNumber < episodes[j].EpisodeNumber
	})
	today := time.Now().UTC()
	for _, episode := range episodes {
		if episode.EpisodeNumber <= 0 || watched[episode.EpisodeNumber] || !hasAired(episode.AirDate, today) {
			continue
		}
		return &EpisodePosition{SeasonNumber: seasonNumber, EpisodeNumber: episode.EpisodeNumber}, true, nil
	}
	return nil, false, nil
}

func (s *Service) resolveOrCreateMedia(ctx context.Context, mediaType string, tmdbID int64, variant string) (Media, error) {
	if media, ok, err := s.store.FindMedia(ctx, mediaType, tmdbID, variant); err != nil || ok {
		return media, err
	}
	var parent *Media
	var detail catalog.MediaDetail
	var err error
	if variant == "specials" {
		if mediaType != "tv" {
			return Media{}, NewHTTPError(400, "Specials are TV-only")
		}
		parentMedia, err := s.resolveOrCreateMedia(ctx, mediaType, tmdbID, "main")
		if err != nil {
			return Media{}, err
		}
		parent = &parentMedia
		detail, err = s.catalog.SpecialsDetail(ctx, int(tmdbID))
	} else {
		detail, err = s.mediaMetadata(ctx, mediaType, int(tmdbID))
	}
	if err != nil {
		return Media{}, err
	}
	media := Media{
		ID:           newID(),
		MediaType:    mediaType,
		TMDBID:       tmdbID,
		Variant:      variant,
		Title:        detail.Title,
		ReleaseDate:  parseDatePointer(detail.ReleaseDate),
		ReleaseYear:  detail.ReleaseYear,
		PosterPath:   detail.PosterPath,
		BackdropPath: detail.BackdropPath,
		Rating10:     detail.Rating10,
		Genres:       detail.Genres,
	}
	if parent != nil {
		media.ParentMediaID = &parent.ID
		seasonNumber := 0
		media.VariantSeasonNumber = &seasonNumber
	}
	if media.Title == "" {
		media.Title = "Untitled"
	}
	return s.store.SaveMedia(ctx, media)
}

func emptyItem(mediaType string, tmdbID int64, variant string) ItemResponse {
	return ItemResponse{MediaType: mediaType, TMDBID: tmdbID, MediaVariant: variant}
}

func itemResponse(mediaType string, tmdbID int64, variant string, entry Entry) ItemResponse {
	return ItemResponse{
		MediaType:    mediaType,
		TMDBID:       tmdbID,
		Status:       stringPointer(entry.Status),
		Favorite:     entry.Favorite,
		Score:        entry.Score,
		StartedAt:    formatTimePointer(entry.StartedAt),
		CompletedAt:  formatTimePointer(entry.CompletedAt),
		Rewatches:    0,
		MediaVariant: variant,
	}
}

func (s *Service) detailResponses(ctx context.Context, entries []Entry, mediaType string) ([]LibraryItemDetailResponse, error) {
	items := make([]LibraryItemDetailResponse, 0, len(entries))
	for _, entry := range entries {
		media, ok, err := s.store.FindMediaByID(ctx, entry.MediaID)
		if err != nil {
			return nil, err
		}
		if !ok || (mediaType != "" && media.MediaType != mediaType) {
			continue
		}
		seasons, err := s.store.FindSeasonProgressForEntry(ctx, entry.ID)
		if err != nil {
			return nil, err
		}
		watchedEpisodes, err := s.store.CountWatchedEpisodes(ctx, entry.ID)
		if err != nil {
			return nil, err
		}
		movieRewatches, err := s.store.CountMovieRewatches(ctx, entry.ID)
		if err != nil {
			return nil, err
		}
		hasUnwatchedAiredEpisode, err := s.hasUnwatchedAiredEpisode(ctx, entry, media)
		if err != nil {
			return nil, err
		}
		activeRewatch, err := s.activeRewatchSummary(ctx, entry.ID, int(media.TMDBID), seasons)
		if err != nil {
			return nil, err
		}
		item := detailResponse(entry, media, seasons, watchedEpisodes, movieRewatches)
		item.HasUnwatchedAiredEpisode = hasUnwatchedAiredEpisode
		item.ActiveRewatch = activeRewatch
		items = append(items, item)
	}
	return items, nil
}

func (s *Service) hasUnwatchedAiredEpisode(ctx context.Context, entry Entry, media Media) (*bool, error) {
	if media.MediaType != "tv" || entry.Status != "watching" {
		return nil, nil
	}
	next, ok, err := s.findNextAiredEpisode(ctx, entry.ID, int(media.TMDBID), media.Variant)
	if err != nil {
		return nil, err
	}
	hasEpisode := ok && next != nil
	return &hasEpisode, nil
}

func (s *Service) activeRewatchSummary(ctx context.Context, libraryEntryID string, tmdbID int, seasons []SeasonProgress) (*ActiveRewatchSummary, error) {
	if libraryEntryID == "" {
		return nil, nil
	}
	var activePass *RewatchPass
	var activeSeason *SeasonProgress
	for i := range seasons {
		season := seasons[i]
		pass, ok, err := s.store.FindActiveSeasonRewatch(ctx, libraryEntryID, season.SeasonNumber)
		if err != nil {
			return nil, err
		}
		if !ok {
			continue
		}
		if activePass == nil || pass.StartedAt.After(activePass.StartedAt) {
			activePass = &pass
			activeSeason = &season
		}
	}
	if activePass == nil || activePass.SeasonNumber == nil {
		return nil, nil
	}
	seasonNumber := *activePass.SeasonNumber
	totalEpisodeCount := (*int)(nil)
	if activeSeason != nil && activeSeason.TotalEpisodeCount != nil && *activeSeason.TotalEpisodeCount > 0 {
		total := *activeSeason.TotalEpisodeCount
		totalEpisodeCount = &total
	}
	rows, err := s.store.FindRewatchEpisodeProgress(ctx, activePass.ID, seasonNumber)
	if err != nil {
		return nil, err
	}
	watched := map[int]bool{}
	for _, row := range rows {
		if row.Watched {
			watched[row.EpisodeNumber] = true
		}
	}
	catalogEpisodes := airedEpisodeNumbers(s.seasonEpisodesOrEmpty(ctx, tmdbID, seasonNumber))
	if len(catalogEpisodes) > 0 {
		total := len(catalogEpisodes)
		totalEpisodeCount = &total
	}
	var nextEpisodeNumber *int
	for _, episodeNumber := range catalogEpisodes {
		if !watched[episodeNumber] {
			value := episodeNumber
			nextEpisodeNumber = &value
			break
		}
	}
	if nextEpisodeNumber == nil && len(catalogEpisodes) == 0 && totalEpisodeCount != nil {
		for episodeNumber := 1; episodeNumber <= *totalEpisodeCount; episodeNumber++ {
			if !watched[episodeNumber] {
				value := episodeNumber
				nextEpisodeNumber = &value
				break
			}
		}
	}
	return &ActiveRewatchSummary{
		SeasonNumber:        seasonNumber,
		NextEpisodeNumber:   nextEpisodeNumber,
		WatchedEpisodeCount: len(watched),
		TotalEpisodeCount:   totalEpisodeCount,
		StartedAt:           formatTimePointer(&activePass.StartedAt),
	}, nil
}

func detailResponse(entry Entry, media Media, seasons []SeasonProgress, watchedEpisodes int, movieRewatches int) LibraryItemDetailResponse {
	seasonSummaries := make([]LibrarySeasonSummary, 0, len(seasons))
	seasonRewatches := 0
	for _, season := range seasons {
		seasonRewatches += season.Rewatches
		var completedAt *string
		if isSeasonComplete(season) {
			completedAt = formatTimePointer(effectiveSeasonCompletedAt(season))
		}
		seasonSummaries = append(seasonSummaries, LibrarySeasonSummary{
			SeasonNumber:        season.SeasonNumber,
			Status:              stringPointer(season.Status),
			Score:               season.Score,
			Completed:           isSeasonComplete(season),
			WatchedEpisodeCount: season.WatchedEpisodeCount,
			TotalEpisodeCount:   season.TotalEpisodeCount,
			StartedAt:           formatTimePointer(effectiveSeasonStartedAt(season)),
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
		StartedAt:           formatTimePointer(entry.StartedAt),
		CompletedAt:         formatTimePointer(entry.CompletedAt),
		LastInteractedAt:    formatTimePointer(&entry.LastInteractedAt),
		Seasons:             seasonSummaries,
		WatchedEpisodeCount: watchedEpisodes,
		Rewatches:           rewatches,
		ActiveRewatch:       nil,
		Genres:              media.Genres,
		MediaVariant:        media.Variant,
		ParentTitle:         nil,
	}
}

func emptySeasonEntry(mediaType string, tmdbID int64, seasonNumber int) SeasonEntryResponse {
	return SeasonEntryResponse{MediaType: mediaType, TMDBID: tmdbID, SeasonNumber: seasonNumber}
}

func seasonEntryResponse(mediaType string, tmdbID int64, season SeasonProgress) SeasonEntryResponse {
	completed := isSeasonComplete(season)
	var completedAt *string
	if completed {
		completedAt = formatTimePointer(effectiveSeasonCompletedAt(season))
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
		StartedAt:           formatTimePointer(effectiveSeasonStartedAt(season)),
		CompletedAt:         completedAt,
		Rewatches:           season.Rewatches,
	}
}

func isSeasonComplete(season SeasonProgress) bool {
	if season.Completed || season.Status == "completed" {
		return true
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
		value := *completedAt
		season.StartedAtOverride = &value
	}
}

func sortProfileItems(items []LibraryItemDetailResponse, sortField string, direction string) {
	desc := direction == "desc"
	sort.SliceStable(items, func(i, j int) bool {
		left := items[i]
		right := items[j]
		var less bool
		switch sortField {
		case "release":
			less = compareOptionalStrings(left.ReleaseDate, right.ReleaseDate, desc)
		case "watched":
			less = compareOptionalStrings(watchedSortDate(left), watchedSortDate(right), desc)
		case "rating":
			less = compareOptionalFloats(left.Score, right.Score, desc)
		default:
			less = compareOptionalStrings(left.LastInteractedAt, right.LastInteractedAt, desc)
		}
		if less {
			return true
		}
		if stableSortTie(left, right) {
			return true
		}
		return false
	})
}

func watchedSortDate(item LibraryItemDetailResponse) *string {
	if item.Status != nil && *item.Status == "completed" {
		return item.CompletedAt
	}
	return item.StartedAt
}

func stableSortTie(left LibraryItemDetailResponse, right LibraryItemDetailResponse) bool {
	if left.LastInteractedAt != nil && right.LastInteractedAt != nil && *left.LastInteractedAt != *right.LastInteractedAt {
		return *left.LastInteractedAt > *right.LastInteractedAt
	}
	return left.TMDBID > right.TMDBID
}

func compareOptionalStrings(left *string, right *string, desc bool) bool {
	if left == nil && right == nil {
		return false
	}
	if left == nil {
		return false
	}
	if right == nil {
		return true
	}
	if desc {
		return *left > *right
	}
	return *left < *right
}

func compareOptionalFloats(left *float64, right *float64, desc bool) bool {
	if left == nil && right == nil {
		return false
	}
	if left == nil {
		return false
	}
	if right == nil {
		return true
	}
	if desc {
		return *left > *right
	}
	return *left < *right
}

// refreshMovieMediaIfStale re-fetches TMDB detail when the cached release
// date is missing or still in the future — TMDB can move a release earlier
// after the row was cached, so a future date cannot be trusted. Past cached
// dates are trusted without a fetch; a catalog failure falls back to the
// cached value.
func (s *Service) refreshMovieMediaIfStale(ctx context.Context, media Media) Media {
	if media.MediaType != "movie" {
		return media
	}
	if media.ReleaseDate != nil && !media.ReleaseDate.UTC().After(todayUTC()) {
		return media
	}
	detail, err := s.mediaMetadata(ctx, "movie", int(media.TMDBID))
	if err != nil {
		return media
	}
	fresh := parseDatePointer(detail.ReleaseDate)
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
	if syncer, ok := s.store.(interface {
		SyncMedia(context.Context, string, int64, string, catalog.MediaDetail) error
	}); ok {
		_ = syncer.SyncMedia(ctx, media.MediaType, media.TMDBID, media.Variant, detail)
		media.ReleaseDate = fresh
		return media
	}
	if sameCalendarDay(fresh, media.ReleaseDate) {
		return media
	}
	media.ReleaseDate = fresh
	_ = s.store.UpdateMediaReleaseDate(ctx, media.MediaType, media.TMDBID, media.Variant, fresh)
	return media
}

func sameCalendarDay(a *time.Time, b *time.Time) bool {
	if a == nil || b == nil {
		return a == nil && b == nil
	}
	return a.UTC().Format(time.DateOnly) == b.UTC().Format(time.DateOnly)
}

func canAdvanceMovie(media Media, entry Entry) bool {
	if entry.Status == "completed" || media.ReleaseDate == nil {
		return false
	}
	releaseDate := media.ReleaseDate.UTC()
	return !releaseDate.After(todayUTC())
}

func hasAired(value *string, today time.Time) bool {
	if value == nil || strings.TrimSpace(*value) == "" {
		return false
	}
	parsed, err := time.Parse(time.DateOnly, strings.TrimSpace(*value))
	if err != nil {
		return false
	}
	return !parsed.After(dateOnlyUTC(today))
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

func hasCatalogDate(value *string) bool {
	return parseCatalogDate(value) != nil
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
	return dateOnlyUTC(time.Now().UTC())
}

func dateOnlyUTC(value time.Time) time.Time {
	utc := value.UTC()
	return time.Date(utc.Year(), utc.Month(), utc.Day(), 0, 0, 0, 0, time.UTC)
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
	parsed, err := time.Parse(time.DateOnly, strings.TrimSpace(*episode.AirDate))
	if err != nil {
		return false
	}
	today := time.Now().UTC()
	todayDate := time.Date(today.Year(), today.Month(), today.Day(), 0, 0, 0, 0, time.UTC)
	return parsed.After(todayDate)
}

func airedEpisodeNumbers(episodes []catalog.SeasonEpisode) []int {
	today := time.Now().UTC()
	values := []int{}
	seen := map[int]bool{}
	for _, episode := range episodes {
		if episode.EpisodeNumber <= 0 || seen[episode.EpisodeNumber] || !hasAired(episode.AirDate, today) {
			continue
		}
		seen[episode.EpisodeNumber] = true
		values = append(values, episode.EpisodeNumber)
	}
	sort.Ints(values)
	return values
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

func normalizeSeasonForVariant(variant string, seasonNumber int) int {
	if variant == "specials" {
		return 0
	}
	return seasonNumber
}

func optionalStatus(value string) (string, error) {
	if strings.TrimSpace(value) == "" {
		return "", nil
	}
	return requestedStatus(&value)
}

func requiredStatus(value string) (string, error) {
	status, err := optionalStatus(value)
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
		instant := parsed.UTC()
		return &instant
	}
	if parsed, err := time.Parse(time.DateOnly, trimmed); err == nil {
		instant := time.Date(parsed.Year(), parsed.Month(), parsed.Day(), 0, 0, 0, 0, time.Local).UTC()
		return &instant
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

func parseDatePointer(value *string) *time.Time {
	if value == nil || strings.TrimSpace(*value) == "" {
		return nil
	}
	parsed, err := time.Parse(time.DateOnly, *value)
	if err != nil {
		return nil
	}
	return &parsed
}

func formatTimePointer(value *time.Time) *string {
	if value == nil {
		return nil
	}
	formatted := value.UTC().Format(time.RFC3339)
	return &formatted
}

func formatDatePointer(value *time.Time) *string {
	if value == nil {
		return nil
	}
	formatted := value.UTC().Format(time.DateOnly)
	return &formatted
}

func stringPointer(value string) *string {
	if value == "" {
		return nil
	}
	return &value
}

func newID() string {
	return strconv.FormatInt(time.Now().UnixNano(), 36) + "-" + strconv.FormatInt(time.Now().UnixNano()%100000, 36)
}
