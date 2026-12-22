package library

import (
	"context"
	"sort"
	"strconv"
	"sync"
	"time"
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

func (s *MemoryStore) FindMediaByID(_ context.Context, mediaID string) (Media, bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, media := range s.media {
		if media.ID == mediaID {
			return media, true, nil
		}
	}
	return Media{}, false, nil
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

func (s *MemoryStore) UpdateMediaReleaseDate(_ context.Context, mediaType string, tmdbID int64, variant string, releaseDate *time.Time) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	key := mediaKey(mediaType, tmdbID, variant)
	media, ok := s.media[key]
	if !ok {
		return nil
	}
	media.ReleaseDate = releaseDate
	s.media[key] = media
	return nil
}

func (s *MemoryStore) FindEntry(_ context.Context, userID string, mediaID string) (Entry, bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	entry, ok := s.entries[entryKey(userID, mediaID)]
	return entry, ok, nil
}

func (s *MemoryStore) ListEntries(_ context.Context, userID string, status string) ([]Entry, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	rows := []Entry{}
	for _, entry := range s.entries {
		if entry.UserID != userID {
			continue
		}
		if status != "" && entry.Status != status {
			continue
		}
		rows = append(rows, entry)
	}
	sort.Slice(rows, func(i, j int) bool {
		return rows[i].LastInteractedAt.After(rows[j].LastInteractedAt)
	})
	return rows, nil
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

func (s *MemoryStore) CountWatchedEpisodes(_ context.Context, libraryEntryID string) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	count := 0
	for _, row := range s.episodes {
		if row.LibraryEntryID == libraryEntryID && row.Watched {
			count++
		}
	}
	return count, nil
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

func (s *MemoryStore) FindSeasonProgressForEntry(_ context.Context, libraryEntryID string) ([]SeasonProgress, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	rows := []SeasonProgress{}
	for _, row := range s.seasons {
		if row.LibraryEntryID == libraryEntryID {
			rows = append(rows, row)
		}
	}
	sort.Slice(rows, func(i, j int) bool {
		return rows[i].SeasonNumber < rows[j].SeasonNumber
	})
	return rows, nil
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

func (s *MemoryStore) CountShowRewatches(_ context.Context, libraryEntryID string) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	count := 0
	for _, pass := range s.rewatches {
		if pass.LibraryEntryID == libraryEntryID && pass.Scope == "season" && pass.Status == "completed" {
			count++
		}
	}
	return count, nil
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

func (s *MemoryStore) CreateLibraryActivity(_ context.Context, activity LibraryActivity) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if activity.ID == "" {
		activity.ID = newID()
	}
	if activity.PostID == "" {
		activity.PostID = newID()
	}
	if activity.CreatedAt.IsZero() {
		activity.CreatedAt = time.Now().UTC()
	}
	s.activities = append(s.activities, activity)
	return nil
}

func (s *MemoryStore) UpsertEpisodeRangeActivity(_ context.Context, activity LibraryActivity, since time.Time, merge func(existingEpisodes []int) (body string, metadata string, firstEpisode int)) (string, error) {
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
		body, metadata, firstEpisode := merge(episodeNumbersFromMetadata(existing.Metadata, existing.EpisodeNumber))
		s.activities[i].Body = body
		s.activities[i].Metadata = metadata
		s.activities[i].EpisodeNumber = &firstEpisode
		return body, nil
	}
	if activity.ID == "" {
		activity.ID = newID()
	}
	if activity.PostID == "" {
		activity.PostID = newID()
	}
	if activity.CreatedAt.IsZero() {
		activity.CreatedAt = time.Now().UTC()
	}
	s.activities = append(s.activities, activity)
	return activity.Body, nil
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
	if len(followees) == 0 {
		return []FollowingStatusResponse{}, nil
	}
	type candidate struct {
		entry Entry
		user  MemoryUser
	}
	matches := []candidate{}
	for followeeID, following := range followees {
		if !following {
			continue
		}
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
		out = append(out, FollowingStatusResponse{
			UserID:    m.user.ID,
			Username:  m.user.Username,
			AvatarURL: m.user.AvatarURL,
			Status:    m.entry.Status,
		})
	}
	return out, nil
}

func (s *MemoryStore) LibraryActivities() []LibraryActivity {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]LibraryActivity, len(s.activities))
	copy(out, s.activities)
	return out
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
