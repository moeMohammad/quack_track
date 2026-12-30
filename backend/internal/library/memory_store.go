package library

import (
	"cmp"
	"context"
	"slices"
	"sort"
	"strconv"
	"sync"
	"time"

	"quacktrack/backend/internal/catalog"
)

type MemoryUser struct {
	ID         string
	Username   string
	AvatarURL  *string
	Active     bool
	Status     string
	Visibility string
}

type MemoryStore struct {
	mu              sync.Mutex
	media           map[string]Media
	entries         map[string]Entry
	episodes        map[string]EpisodeProgress
	seasons         map[string]SeasonProgress
	rewatches       map[string]RewatchPass
	rewatchEpisodes map[string]RewatchEpisodeProgress
	activities      []LibraryActivity
	users           map[string]MemoryUser
	follows         map[string]map[string]bool
}

func NewMemoryStore() *MemoryStore {
	return &MemoryStore{
		media:           map[string]Media{},
		entries:         map[string]Entry{},
		episodes:        map[string]EpisodeProgress{},
		seasons:         map[string]SeasonProgress{},
		rewatches:       map[string]RewatchPass{},
		rewatchEpisodes: map[string]RewatchEpisodeProgress{},
		activities:      []LibraryActivity{},
		users:           map[string]MemoryUser{},
		follows:         map[string]map[string]bool{},
	}
}

func (s *MemoryStore) FindMedia(_ context.Context, mediaType string, tmdbID int64, variant string) (Media, bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	media, ok := s.media[mediaKey(mediaType, tmdbID, variant)]
	return media, ok, nil
}

func (s *MemoryStore) SaveMedia(_ context.Context, media Media) (Media, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if media.ID == "" {
		media.ID = newID()
	}
	s.media[mediaKey(media.MediaType, media.TMDBID, media.Variant)] = media
	return media, nil
}

func (s *MemoryStore) SyncMedia(_ context.Context, mediaType string, tmdbID int64, variant string, detail catalog.MediaDetail) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	key := mediaKey(mediaType, tmdbID, variant)
	media, ok := s.media[key]
	if !ok {
		return nil
	}
	media.Title = detail.Title
	media.ReleaseDate = parseCatalogDate(detail.ReleaseDate)
	media.ReleaseYear = detail.ReleaseYear
	media.PosterPath = detail.PosterPath
	media.BackdropPath = detail.BackdropPath
	media.Rating10 = detail.Rating10
	media.Genres = detail.Genres
	s.media[key] = media
	return nil
}

func (s *MemoryStore) FindEntry(_ context.Context, userID string, mediaID string) (Entry, bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	entry, ok := s.entries[entryKey(userID, mediaID)]
	return entry, ok, nil
}

func (s *MemoryStore) ListEntriesWithMedia(_ context.Context, userID string, mediaType string, status string, inProgressOnly bool) ([]EntryWithMedia, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	rows := s.entriesWithMedia(userID, mediaType, status)
	if inProgressOnly {
		rows = slices.DeleteFunc(rows, func(row EntryWithMedia) bool {
			return row.Entry.Status != "watching" && !s.hasActiveSeasonRewatch(row.Entry.ID)
		})
	}
	return rows, nil
}

func (s *MemoryStore) PageEntriesWithMedia(_ context.Context, userID string, mediaType string, status string, sortField string, direction string, limit int, offset int) ([]EntryWithMedia, int64, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	rows := s.entriesWithMedia(userID, mediaType, status)
	sortEntriesWithMedia(rows, sortField, direction)
	total := int64(len(rows))
	start := min(offset, len(rows))
	end := min(start+limit, len(rows))
	return rows[start:end], total, nil
}

func (s *MemoryStore) CountEntriesByStatus(_ context.Context, userID string, mediaType string) (LibraryStatusCountsResponse, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	counts := LibraryStatusCountsResponse{}
	for _, row := range s.entriesWithMedia(userID, mediaType, "") {
		switch row.Entry.Status {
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

func (s *MemoryStore) ListWatchingTVMedia(_ context.Context, userID string) ([]Media, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	shows := []Media{}
	for _, row := range s.entriesWithMedia(userID, "tv", "watching") {
		shows = append(shows, row.Media)
	}
	return shows, nil
}

func (s *MemoryStore) BatchEnrichEntries(_ context.Context, tvEntryIDs []string, movieEntryIDs []string) (BatchEntryEnrichment, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	result := BatchEntryEnrichment{
		SeasonsByEntry:         map[string][]SeasonProgress{},
		SeasonRewatchesByEntry: map[string]map[int]int{},
		WatchedCountsByEntry:   map[string]int{},
		MovieRewatchesByEntry:  map[string]int{},
		ActiveRewatchByEntry:   map[string]RewatchPass{},
		RewatchEpisodesByPass:  map[string][]RewatchEpisodeProgress{},
	}
	for _, entryID := range tvEntryIDs {
		result.SeasonsByEntry[entryID] = s.seasonsForEntry(entryID)
	}
	for _, row := range s.episodes {
		if row.Watched && slices.Contains(tvEntryIDs, row.LibraryEntryID) {
			result.WatchedCountsByEntry[row.LibraryEntryID]++
		}
	}
	for _, pass := range s.rewatches {
		switch {
		case pass.Scope == "movie" && pass.Status == "completed" && slices.Contains(movieEntryIDs, pass.LibraryEntryID):
			result.MovieRewatchesByEntry[pass.LibraryEntryID]++
		case pass.Scope == "season" && pass.Status == "completed" && slices.Contains(tvEntryIDs, pass.LibraryEntryID):
			if result.SeasonRewatchesByEntry[pass.LibraryEntryID] == nil {
				result.SeasonRewatchesByEntry[pass.LibraryEntryID] = map[int]int{}
			}
			result.SeasonRewatchesByEntry[pass.LibraryEntryID][*pass.SeasonNumber]++
		case pass.Scope == "season" && pass.Status == "active" && slices.Contains(tvEntryIDs, pass.LibraryEntryID):
			latest, ok := result.ActiveRewatchByEntry[pass.LibraryEntryID]
			if !ok || pass.StartedAt.After(latest.StartedAt) {
				result.ActiveRewatchByEntry[pass.LibraryEntryID] = pass
			}
		}
	}
	for _, pass := range result.ActiveRewatchByEntry {
		for _, row := range s.rewatchEpisodes {
			if row.RewatchPassID == pass.ID {
				result.RewatchEpisodesByPass[pass.ID] = append(result.RewatchEpisodesByPass[pass.ID], row)
			}
		}
	}
	return result, nil
}

// entriesWithMedia returns the matching entries, most recent first. The caller
// must hold s.mu.
func (s *MemoryStore) entriesWithMedia(userID string, mediaType string, status string) []EntryWithMedia {
	mediaByID := map[string]Media{}
	for _, media := range s.media {
		mediaByID[media.ID] = media
	}
	rows := []EntryWithMedia{}
	for _, entry := range s.entries {
		media, ok := mediaByID[entry.MediaID]
		if !ok || entry.UserID != userID ||
			(mediaType != "" && media.MediaType != mediaType) ||
			(status != "" && entry.Status != status) {
			continue
		}
		rows = append(rows, EntryWithMedia{Entry: entry, Media: media})
	}
	sortEntriesWithMedia(rows, "default", "desc")
	return rows
}

func (s *MemoryStore) hasActiveSeasonRewatch(libraryEntryID string) bool {
	for _, pass := range s.rewatches {
		if pass.LibraryEntryID == libraryEntryID && pass.Scope == "season" && pass.Status == "active" {
			return true
		}
	}
	return false
}

// sortEntriesWithMedia mirrors the ORDER BY of the Postgres PageEntriesWithMedia.
func sortEntriesWithMedia(rows []EntryWithMedia, sortField string, direction string) {
	slices.SortFunc(rows, func(left EntryWithMedia, right EntryWithMedia) int {
		var order int
		switch sortField {
		case "release":
			order = compareNullsLast(left.Media.ReleaseDate, right.Media.ReleaseDate, direction, time.Time.Compare)
		case "watched":
			order = compareNullsLast(watchedSortDate(left.Entry), watchedSortDate(right.Entry), direction, time.Time.Compare)
		case "rating":
			order = compareNullsLast(left.Entry.Score, right.Entry.Score, direction, cmp.Compare[float64])
		default:
			order = compareNullsLast(&left.Entry.LastInteractedAt, &right.Entry.LastInteractedAt, direction, time.Time.Compare)
		}
		return cmp.Or(
			order,
			right.Entry.LastInteractedAt.Compare(left.Entry.LastInteractedAt),
			cmp.Compare(right.Media.TMDBID, left.Media.TMDBID),
		)
	})
}

func watchedSortDate(entry Entry) *time.Time {
	if entry.Status == "completed" {
		return entry.CompletedAt
	}
	return entry.StartedAt
}

func compareNullsLast[T any](left *T, right *T, direction string, compare func(T, T) int) int {
	switch {
	case left == nil && right == nil:
		return 0
	case left == nil:
		return 1
	case right == nil:
		return -1
	case direction == "asc":
		return compare(*left, *right)
	default:
		return compare(*right, *left)
	}
}

func (s *MemoryStore) SaveEntry(_ context.Context, entry Entry) (Entry, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if entry.ID == "" {
		entry.ID = newID()
	}
	s.entries[entryKey(entry.UserID, entry.MediaID)] = entry
	return entry, nil
}

func (s *MemoryStore) CompleteEntry(_ context.Context, entryID string, completedAt time.Time) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	for key, entry := range s.entries {
		if entry.ID != entryID {
			continue
		}
		entry.Status = "completed"
		entry.CompletedAt = &completedAt
		if entry.StartedAt != nil && entry.StartedAt.After(completedAt) {
			entry.StartedAt = &completedAt
		}
		if completedAt.After(entry.LastInteractedAt) {
			entry.LastInteractedAt = completedAt
		}
		s.entries[key] = entry
	}
	return nil
}

func (s *MemoryStore) DeleteEntry(_ context.Context, userID string, mediaID string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.entries, entryKey(userID, mediaID))
	return nil
}

func (s *MemoryStore) FindEpisodeProgress(_ context.Context, libraryEntryID string, seasonNumber int) ([]EpisodeProgress, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	rows := []EpisodeProgress{}
	for _, row := range s.episodes {
		if row.LibraryEntryID == libraryEntryID && row.SeasonNumber == seasonNumber {
			rows = append(rows, row)
		}
	}
	sort.Slice(rows, func(i, j int) bool {
		return rows[i].EpisodeNumber < rows[j].EpisodeNumber
	})
	return rows, nil
}

func (s *MemoryStore) FindEpisodeProgressEntry(_ context.Context, libraryEntryID string, seasonNumber int, episodeNumber int) (EpisodeProgress, bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	row, ok := s.episodes[episodeKey(libraryEntryID, seasonNumber, episodeNumber)]
	return row, ok, nil
}

func (s *MemoryStore) FindLastWatchedEpisode(_ context.Context, libraryEntryID string) (EpisodeProgress, bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var last EpisodeProgress
	found := false
	for _, row := range s.episodes {
		if row.LibraryEntryID != libraryEntryID || !row.Watched {
			continue
		}
		if !found || row.SeasonNumber > last.SeasonNumber || (row.SeasonNumber == last.SeasonNumber && row.EpisodeNumber > last.EpisodeNumber) {
			last = row
			found = true
		}
	}
	return last, found, nil
}

func (s *MemoryStore) SaveEpisodeProgress(_ context.Context, progress EpisodeProgress) (EpisodeProgress, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if progress.ID == "" {
		progress.ID = newID()
	}
	s.episodes[episodeKey(progress.LibraryEntryID, progress.SeasonNumber, progress.EpisodeNumber)] = progress
	return progress, nil
}

func (s *MemoryStore) SaveEpisodeProgressBatch(_ context.Context, libraryEntryID string, items []EpisodeBatchUpsertItem, now time.Time) ([]int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var newlyWatched []int
	for _, item := range items {
		key := episodeKey(libraryEntryID, item.SeasonNumber, item.EpisodeNumber)
		progress, ok := s.episodes[key]
		if !ok {
			progress = EpisodeProgress{
				ID:             newID(),
				LibraryEntryID: libraryEntryID,
				SeasonNumber:   item.SeasonNumber,
				EpisodeNumber:  item.EpisodeNumber,
			}
		}
		if item.Watched {
			if !progress.Watched {
				progress.WatchCount++
				progress.LastWatchedAt = &now
				newlyWatched = append(newlyWatched, item.EpisodeNumber)
			}
			if progress.FirstWatchedAt == nil {
				progress.FirstWatchedAt = &now
			}
		}
		progress.Watched = item.Watched
		s.episodes[key] = progress
	}
	return newlyWatched, nil
}

func (s *MemoryStore) FindSeasonProgressForEntry(_ context.Context, libraryEntryID string) ([]SeasonProgress, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.seasonsForEntry(libraryEntryID), nil
}

// seasonsForEntry requires the caller to hold s.mu.
func (s *MemoryStore) seasonsForEntry(libraryEntryID string) []SeasonProgress {
	rows := []SeasonProgress{}
	for _, row := range s.seasons {
		if row.LibraryEntryID == libraryEntryID {
			rows = append(rows, row)
		}
	}
	sort.Slice(rows, func(i, j int) bool {
		return rows[i].SeasonNumber < rows[j].SeasonNumber
	})
	return rows
}

func (s *MemoryStore) FindSeasonProgress(_ context.Context, libraryEntryID string, seasonNumber int) (SeasonProgress, bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	row, ok := s.seasons[seasonKey(libraryEntryID, seasonNumber)]
	return row, ok, nil
}

func (s *MemoryStore) SaveSeasonProgress(_ context.Context, progress SeasonProgress) (SeasonProgress, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if progress.ID == "" {
		progress.ID = newID()
	}
	s.seasons[seasonKey(progress.LibraryEntryID, progress.SeasonNumber)] = progress
	return progress, nil
}

func (s *MemoryStore) SaveRewatchPass(_ context.Context, pass RewatchPass) (RewatchPass, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if pass.ID == "" {
		pass.ID = newID()
	}
	s.rewatches[pass.ID] = pass
	return pass, nil
}

func (s *MemoryStore) CountMovieRewatches(_ context.Context, libraryEntryID string) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	count := 0
	for _, pass := range s.rewatches {
		if pass.LibraryEntryID == libraryEntryID && pass.Scope == "movie" && pass.Status == "completed" {
			count++
		}
	}
	return count, nil
}

func (s *MemoryStore) FindActiveSeasonRewatch(_ context.Context, libraryEntryID string, seasonNumber int) (RewatchPass, bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, pass := range s.rewatches {
		if pass.LibraryEntryID == libraryEntryID && pass.Scope == "season" && pass.Status == "active" && pass.SeasonNumber != nil && *pass.SeasonNumber == seasonNumber {
			return pass, true, nil
		}
	}
	return RewatchPass{}, false, nil
}

func (s *MemoryStore) CountSeasonRewatches(_ context.Context, libraryEntryID string, seasonNumber int) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	count := 0
	for _, pass := range s.rewatches {
		if pass.LibraryEntryID == libraryEntryID && pass.Scope == "season" && pass.Status == "completed" && pass.SeasonNumber != nil && *pass.SeasonNumber == seasonNumber {
			count++
		}
	}
	return count, nil
}

func (s *MemoryStore) CountCompletedSeasonRewatchesByEntry(_ context.Context, libraryEntryID string) (map[int]int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	counts := map[int]int{}
	for _, pass := range s.rewatches {
		if pass.LibraryEntryID == libraryEntryID && pass.Scope == "season" && pass.Status == "completed" && pass.SeasonNumber != nil {
			counts[*pass.SeasonNumber]++
		}
	}
	return counts, nil
}

func (s *MemoryStore) FindRewatchEpisodeProgress(_ context.Context, rewatchPassID string, seasonNumber int) ([]RewatchEpisodeProgress, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	rows := []RewatchEpisodeProgress{}
	for _, row := range s.rewatchEpisodes {
		if row.RewatchPassID == rewatchPassID && row.SeasonNumber == seasonNumber {
			rows = append(rows, row)
		}
	}
	sort.Slice(rows, func(i, j int) bool {
		return rows[i].EpisodeNumber < rows[j].EpisodeNumber
	})
	return rows, nil
}

func (s *MemoryStore) FindRewatchEpisodeProgressEntry(_ context.Context, rewatchPassID string, seasonNumber int, episodeNumber int) (RewatchEpisodeProgress, bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	row, ok := s.rewatchEpisodes[rewatchEpisodeKey(rewatchPassID, seasonNumber, episodeNumber)]
	return row, ok, nil
}

func (s *MemoryStore) SaveRewatchEpisodeProgress(_ context.Context, progress RewatchEpisodeProgress) (RewatchEpisodeProgress, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if progress.ID == "" {
		progress.ID = newID()
	}
	s.rewatchEpisodes[rewatchEpisodeKey(progress.RewatchPassID, progress.SeasonNumber, progress.EpisodeNumber)] = progress
	return progress, nil
}

func (s *MemoryStore) SaveRewatchEpisodeProgressBatch(_ context.Context, rewatchPassID string, seasonNumber int, items []RewatchEpisodeBatchUpsertItem, now time.Time) ([]int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var newlyWatched []int
	for _, item := range items {
		key := rewatchEpisodeKey(rewatchPassID, seasonNumber, item.EpisodeNumber)
		progress, ok := s.rewatchEpisodes[key]
		if !ok {
			progress = RewatchEpisodeProgress{
				ID:            newID(),
				RewatchPassID: rewatchPassID,
				SeasonNumber:  seasonNumber,
				EpisodeNumber: item.EpisodeNumber,
			}
		}
		progress.WatchedAt = nil
		if item.Watched {
			progress.WatchedAt = &now
			if !progress.Watched {
				newlyWatched = append(newlyWatched, item.EpisodeNumber)
			}
		}
		progress.Watched = item.Watched
		s.rewatchEpisodes[key] = progress
	}
	return newlyWatched, nil
}

func (s *MemoryStore) CreateLibraryActivity(_ context.Context, activity LibraryActivity) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if activity.CreatedAt.IsZero() {
		activity.CreatedAt = time.Now().UTC()
	}
	s.activities = append(s.activities, activity)
	return nil
}

func (s *MemoryStore) UpsertEpisodeRangeActivity(_ context.Context, activity LibraryActivity, since time.Time, merge func(existingEpisodes []int) (body string, metadata string, firstEpisode int)) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	for i := len(s.activities) - 1; i >= 0; i-- {
		existing := s.activities[i]
		if existing.ActorID != activity.ActorID ||
			existing.ActivityType != activity.ActivityType ||
			existing.MediaID != activity.MediaID ||
			existing.LibraryEntryID != activity.LibraryEntryID ||
			existing.SeasonNumber == nil ||
			activity.SeasonNumber == nil ||
			*existing.SeasonNumber != *activity.SeasonNumber ||
			existing.CreatedAt.Before(since) {
			continue
		}
		body, metadata, firstEpisode := merge(EpisodeNumbersFromMetadata(existing.Metadata, existing.EpisodeNumber))
		s.activities[i].Body = body
		s.activities[i].Metadata = metadata
		s.activities[i].EpisodeNumber = &firstEpisode
		return nil
	}
	if activity.CreatedAt.IsZero() {
		activity.CreatedAt = time.Now().UTC()
	}
	s.activities = append(s.activities, activity)
	return nil
}

func (s *MemoryStore) SetUser(user MemoryUser) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if user.Status == "" {
		user.Status = "active"
	}
	if user.Visibility == "" {
		user.Visibility = "public"
	}
	s.users[user.ID] = user
}

func (s *MemoryStore) SetFollow(followerID string, followeeID string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.follows[followerID] == nil {
		s.follows[followerID] = map[string]bool{}
	}
	s.follows[followerID][followeeID] = true
}

func (s *MemoryStore) ListFollowingStatuses(_ context.Context, viewerID string, mediaType string, tmdbID int64, variant string, limit int) ([]FollowingStatusResponse, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	media, ok := s.media[mediaKey(mediaType, tmdbID, variant)]
	if !ok {
		return []FollowingStatusResponse{}, nil
	}
	followees := s.follows[viewerID]
	type candidate struct {
		entry Entry
		user  MemoryUser
	}
	matches := []candidate{}
	for followeeID := range followees {
		user, ok := s.users[followeeID]
		if !ok || !user.Active || user.Status != "active" || user.Visibility != "public" {
			continue
		}
		entry, ok := s.entries[entryKey(followeeID, media.ID)]
		if !ok {
			continue
		}
		matches = append(matches, candidate{entry: entry, user: user})
	}
	sort.Slice(matches, func(i, j int) bool {
		if !matches[i].entry.LastInteractedAt.Equal(matches[j].entry.LastInteractedAt) {
			return matches[i].entry.LastInteractedAt.After(matches[j].entry.LastInteractedAt)
		}
		return matches[i].user.Username < matches[j].user.Username
	})
	if limit > 0 && len(matches) > limit {
		matches = matches[:limit]
	}
	out := make([]FollowingStatusResponse, 0, len(matches))
	for _, m := range matches {
		var score *float64
		if m.entry.Score != nil {
			score = new(*m.entry.Score)
		}
		out = append(out, FollowingStatusResponse{
			UserID:    m.user.ID,
			Username:  m.user.Username,
			AvatarURL: m.user.AvatarURL,
			Status:    m.entry.Status,
			Score:     score,
		})
	}
	return out, nil
}

func (s *MemoryStore) LibraryActivities() []LibraryActivity {
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.Clone(s.activities)
}

func mediaKey(mediaType string, tmdbID int64, variant string) string {
	return mediaType + ":" + strconv.FormatInt(tmdbID, 10) + ":" + variant
}

func entryKey(userID string, mediaID string) string {
	return userID + ":" + mediaID
}

func episodeKey(libraryEntryID string, seasonNumber int, episodeNumber int) string {
	return libraryEntryID + ":" + strconv.Itoa(seasonNumber) + ":" + strconv.Itoa(episodeNumber)
}

func seasonKey(libraryEntryID string, seasonNumber int) string {
	return libraryEntryID + ":" + strconv.Itoa(seasonNumber)
}

func rewatchEpisodeKey(rewatchPassID string, seasonNumber int, episodeNumber int) string {
	return rewatchPassID + ":" + strconv.Itoa(seasonNumber) + ":" + strconv.Itoa(episodeNumber)
}
