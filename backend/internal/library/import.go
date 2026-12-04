package library

import (
	"context"
	"errors"
	"log/slog"
	"math"
	"sync"
	"time"

	"quacktrack/backend/internal/catalog"
)

const maxConcurrentImportLookups = 4

const (
	// Import runs in small batches driven by the browser, because Cloud Run
	// freezes background work and each item can need several TMDB calls.
	maxImportBatchItems    = 25
	maxImportBatchEpisodes = 3000

	ImportOutcomeImported  = "imported"
	ImportOutcomeExists    = "exists"
	ImportOutcomeUnmatched = "unmatched"
	ImportOutcomeFailed    = "failed"
)

type ImportEpisode struct {
	Season  int `json:"season"`
	Episode int `json:"episode"`
}

type ImportItem struct {
	MediaType *string         `json:"mediaType"`
	TMDBID    *int64          `json:"tmdbId"`
	IMDbID    *string         `json:"imdbId"`
	Title     *string         `json:"title"`
	Year      *int            `json:"year"`
	Status    string          `json:"status"`
	Score     *float64        `json:"score"`
	WatchedAt *string         `json:"watchedAt"`
	Episodes  []ImportEpisode `json:"episodes"`
}

type ImportRequest struct {
	Items []ImportItem `json:"items"`
}

type ImportResult struct {
	Outcome   string  `json:"outcome"`
	MediaType *string `json:"mediaType"`
	TMDBID    *int64  `json:"tmdbId"`
	Title     *string `json:"title"`
}

type ImportResponse struct {
	Results []ImportResult `json:"results"`
}

// ImportBatch adds titles from another service. It differs from UpsertItem on
// purpose: nothing is posted to followers' feeds, and an existing entry is never
// changed, so running the same file twice is safe. Only a canceled request stops
// the batch; one bad title is reported and the rest continue.
func (s *Service) ImportBatch(ctx context.Context, userID string, request ImportRequest) (ImportResponse, error) {
	if len(request.Items) == 0 || len(request.Items) > maxImportBatchItems {
		return ImportResponse{}, NewHTTPError(400, "Import batches must contain between 1 and 25 items")
	}
	episodes := 0
	for _, item := range request.Items {
		episodes += len(item.Episodes)
	}
	if episodes > maxImportBatchEpisodes {
		return ImportResponse{}, NewHTTPError(400, "Import batch has too many episodes")
	}
	type resolvedTarget struct {
		mediaType string
		tmdbID    int64
		found     bool
		err       error
	}
	resolved := make([]resolvedTarget, len(request.Items))
	workerCount := min(len(request.Items), maxConcurrentImportLookups)
	indices := make(chan int, len(request.Items))
	for i := range request.Items {
		indices <- i
	}
	close(indices)
	var wg sync.WaitGroup
	for w := 0; w < workerCount; w++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := range indices {
				if ctx.Err() != nil {
					return
				}
				mt, id, found, err := s.resolveImportTarget(ctx, request.Items[i])
				resolved[i] = resolvedTarget{mediaType: mt, tmdbID: id, found: found, err: err}
			}
		}()
	}
	wg.Wait()
	if ctx.Err() != nil {
		return ImportResponse{}, ctx.Err()
	}

	results := make([]ImportResult, 0, len(request.Items))
	for i, item := range request.Items {
		res := resolved[i]
		var result ImportResult
		var err error
		if res.err != nil {
			result = ImportResult{Outcome: ImportOutcomeFailed, MediaType: item.MediaType, TMDBID: item.TMDBID, Title: item.Title}
			err = res.err
		} else if !res.found {
			result = ImportResult{Outcome: ImportOutcomeUnmatched, MediaType: item.MediaType, TMDBID: item.TMDBID, Title: item.Title}
		} else {
			result, err = s.importResolvedItem(ctx, userID, item, res.mediaType, res.tmdbID)
		}
		if ctx.Err() != nil {
			return ImportResponse{}, ctx.Err()
		}
		if err != nil {
			slog.Error("import title", "error", err)
			result.Outcome = ImportOutcomeFailed
		}
		results = append(results, result)
	}
	return ImportResponse{Results: results}, nil
}

func (s *Service) importResolvedItem(ctx context.Context, userID string, item ImportItem, mediaType string, tmdbID int64) (ImportResult, error) {
	result := ImportResult{Outcome: ImportOutcomeUnmatched, MediaType: &mediaType, TMDBID: &tmdbID, Title: item.Title}
	media, err := s.resolveOrCreateMedia(ctx, mediaType, tmdbID, "main")
	if isCatalogNotFound(err) {
		return result, nil
	}
	if err != nil {
		return result, err
	}
	result.Title = &media.Title

	existing, exists, err := s.store.FindEntry(ctx, userID, media.ID)
	if err != nil {
		return result, err
	}
	if exists {
		result.Outcome = ImportOutcomeExists
		// Episodes only ever add history, and this lets a failed import resume.
		if existing.Status != "completed" {
			return result, s.importEpisodes(ctx, existing, tmdbID, item.Episodes)
		}
		return result, nil
	}
	saved, err := s.store.SaveEntry(ctx, newImportEntry(userID, media, item, time.Now().UTC()))
	if err != nil {
		return result, err
	}
	result.Outcome = ImportOutcomeImported
	return result, s.importEpisodes(ctx, saved, tmdbID, item.Episodes)
}

func (s *Service) resolveImportTarget(ctx context.Context, item ImportItem) (string, int64, bool, error) {
	if item.MediaType != nil && item.TMDBID != nil && *item.TMDBID > 0 {
		mediaType, _, err := normalizeMedia(*item.MediaType, "main")
		return mediaType, *item.TMDBID, err == nil, nil
	}
	if item.IMDbID != nil && *item.IMDbID != "" {
		match, found, err := s.catalog.FindByIMDbID(ctx, *item.IMDbID)
		return match.MediaType, int64(match.TMDBID), found, err
	}
	if item.Title == nil || *item.Title == "" || item.MediaType == nil {
		return "", 0, false, nil
	}
	mediaType, _, err := normalizeMedia(*item.MediaType, "main")
	if err != nil {
		return "", 0, false, nil
	}
	tmdbID, found, err := s.catalog.MatchTitle(ctx, mediaType, *item.Title, item.Year)
	return mediaType, int64(tmdbID), found, err
}

func isCatalogNotFound(err error) bool {
	var notFound catalog.NotFoundError
	if errors.As(err, &notFound) {
		return true
	}
	var apiError catalog.APIError
	return errors.As(err, &apiError) && apiError.StatusCode == 404
}

func newImportEntry(userID string, media Media, item ImportItem, now time.Time) Entry {
	watchedAt := parseImportDate(item.WatchedAt, now)
	interactedAt := now
	if watchedAt != nil {
		interactedAt = *watchedAt
	}
	entry := Entry{
		ID:               newID(),
		UserID:           userID,
		MediaID:          media.ID,
		Status:           importStatus(media, item, now),
		LastInteractedAt: interactedAt,
		CreatedAt:        now,
		UpdatedAt:        now,
	}
	if entry.Status == "planning" {
		return entry
	}
	entry.Score = importScore(item.Score)
	if entry.Status == "completed" {
		entry.CompletedAt = &interactedAt
	}
	entry.StartedAt = &interactedAt
	return entry
}

func importStatus(media Media, item ImportItem, now time.Time) string {
	if item.Status == "planning" || (media.ReleaseDate != nil && media.ReleaseDate.After(now)) {
		return "planning"
	}
	if media.MediaType == "movie" {
		return "completed"
	}
	// A rating on another site doesn't prove someone finished a show, and
	// marking it completed would claim every episode was watched.
	return "watching"
}

func importScore(score *float64) *float64 {
	if score == nil || *score < 0 || *score > 10 {
		return nil
	}
	rounded := math.Round(*score*10) / 10
	return &rounded
}

func parseImportDate(value *string, now time.Time) *time.Time {
	if value == nil {
		return nil
	}
	parsed := parseTimePointer(value)
	if parsed == nil {
		parsed = parseDatePointer(value)
	}
	if parsed == nil || parsed.After(now) {
		return nil
	}
	utc := parsed.UTC()
	return &utc
}

func (s *Service) importEpisodes(ctx context.Context, entry Entry, tmdbID int64, episodes []ImportEpisode) error {
	seasons := map[int]bool{}
	batchItems := make([]EpisodeBatchUpsertItem, 0, len(episodes))
	for _, episode := range episodes {
		// Season 0 belongs to the separate specials entry.
		if episode.Season <= 0 || episode.Episode <= 0 {
			continue
		}
		seasons[episode.Season] = true
		batchItems = append(batchItems, EpisodeBatchUpsertItem{
			SeasonNumber:  episode.Season,
			EpisodeNumber: episode.Episode,
			Watched:       true,
		})
	}
	if len(batchItems) == 0 {
		return nil
	}
	if batchStore, ok := s.store.(batchLibraryStore); ok {
		if _, err := batchStore.SaveEpisodeProgressBatch(ctx, entry.ID, batchItems, time.Now().UTC()); err != nil {
			return err
		}
	} else {
		for _, item := range batchItems {
			if _, _, err := s.setEpisode(ctx, entry.ID, item.SeasonNumber, item.EpisodeNumber, true); err != nil {
				return err
			}
		}
	}
	for seasonNumber := range seasons {
		if _, err := s.syncSeasonProgressCounts(ctx, entry.ID, seasonNumber); err != nil {
			return err
		}
	}
	return s.completeImportedSeasons(ctx, entry, tmdbID)
}

// completeImportedSeasons marks fully watched seasons as complete, and finishes
// the show once it has ended and every season is done. Without this, finished
// shows would stay in "watching" and fill Airing soon with nothing to air.
func (s *Service) completeImportedSeasons(ctx context.Context, entry Entry, tmdbID int64) error {
	detail, err := s.mediaMetadata(ctx, "tv", int(tmdbID))
	if err != nil {
		return err
	}
	progress, err := s.store.FindSeasonProgressForEntry(ctx, entry.ID)
	if err != nil {
		return err
	}
	watched := map[int]int{}
	for _, season := range progress {
		watched[season.SeasonNumber] = season.WatchedEpisodeCount
	}
	everySeasonDone := true
	for _, season := range detail.Seasons {
		if season.SeasonNumber <= 0 {
			continue
		}
		if season.EpisodeCount == 0 || watched[season.SeasonNumber] < season.EpisodeCount {
			everySeasonDone = false
			continue
		}
		if err := s.silentlyCompleteSeason(ctx, entry.ID, season); err != nil {
			return err
		}
	}
	if !everySeasonDone || !isTVEnded(detail.Status) {
		return nil
	}
	// The date comes from the imported history, so a show finished years ago
	// doesn't read as finished today.
	completedAt := entry.LastInteractedAt
	entry.Status = "completed"
	entry.CompletedAt = &completedAt
	entry.UpdatedAt = time.Now().UTC()
	_, err = s.store.SaveEntry(ctx, entry)
	return err
}
