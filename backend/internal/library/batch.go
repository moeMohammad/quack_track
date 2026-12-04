package library

import (
	"context"
	"sync"
	"time"

	"quacktrack/backend/internal/catalog"
)

type EntryWithMedia struct {
	Entry Entry
	Media Media
}

type BatchEntryEnrichment struct {
	SeasonsByEntry       map[string][]SeasonProgress
	WatchedCountsByEntry map[string]int
	MovieRewatchesByEntry map[string]int
	ActiveRewatchByEntry map[string]RewatchPass
	RewatchEpisodesByPass map[string][]RewatchEpisodeProgress
}

type EpisodeBatchUpsertItem struct {
	SeasonNumber  int
	EpisodeNumber int
	Watched       bool
}

type RewatchEpisodeBatchUpsertItem struct {
	EpisodeNumber int
	Watched       bool
}

type metadataCatalog interface {
	MediaMetadata(context.Context, string, int) (catalog.MediaDetail, error)
}

type batchLibraryStore interface {
	CountEntriesByStatus(ctx context.Context, userID string, mediaType string) (LibraryStatusCountsResponse, error)
	ListEntriesWithMedia(ctx context.Context, userID string, mediaType string, status string, inProgressOnly bool) ([]EntryWithMedia, error)
	PageEntriesWithMedia(ctx context.Context, userID string, mediaType string, status string, sortField string, direction string, limit int, offset int) ([]EntryWithMedia, int64, error)
	BatchEnrichEntries(ctx context.Context, tvEntryIDs []string, movieEntryIDs []string) (BatchEntryEnrichment, error)
	ListWatchingTVMedia(ctx context.Context, userID string) ([]Media, error)
	CountCompletedSeasonRewatchesByEntry(ctx context.Context, libraryEntryID string) (map[int]int, error)
	SaveEpisodeProgressBatch(ctx context.Context, libraryEntryID string, items []EpisodeBatchUpsertItem, now time.Time) (newlyWatched []int, err error)
	SaveRewatchEpisodeProgressBatch(ctx context.Context, rewatchPassID string, seasonNumber int, items []RewatchEpisodeBatchUpsertItem, now time.Time) (newlyWatched []int, err error)
}

func (s *Service) mediaMetadata(ctx context.Context, mediaType string, tmdbID int) (catalog.MediaDetail, error) {
	if light, ok := s.catalog.(metadataCatalog); ok {
		return light.MediaMetadata(ctx, mediaType, tmdbID)
	}
	return s.catalog.MediaDetail(ctx, mediaType, tmdbID)
}

// ListInProgressForUser returns only entries that are currently being watched
// or have an active season rewatch, avoiding full-library transfers on Home.
func (s *Service) ListInProgressForUser(ctx context.Context, userID string) ([]LibraryItemDetailResponse, error) {
	if batchStore, ok := s.store.(batchLibraryStore); ok {
		rows, err := batchStore.ListEntriesWithMedia(ctx, userID, "", "", true)
		if err != nil {
			return nil, err
		}
		return s.enrichEntriesWithMedia(ctx, batchStore, rows)
	}
	all, err := s.ListForUser(ctx, userID, "", "")
	if err != nil {
		return nil, err
	}
	filtered := make([]LibraryItemDetailResponse, 0, len(all))
	for _, item := range all {
		if (item.Status != nil && *item.Status == "watching") || item.ActiveRewatch != nil {
			filtered = append(filtered, item)
		}
	}
	return filtered, nil
}

func (s *Service) enrichEntriesWithMedia(ctx context.Context, batchStore batchLibraryStore, rows []EntryWithMedia) ([]LibraryItemDetailResponse, error) {
	if len(rows) == 0 {
		return []LibraryItemDetailResponse{}, nil
	}
	tvEntryIDs := make([]string, 0, len(rows))
	movieEntryIDs := make([]string, 0, len(rows))
	for _, row := range rows {
		if row.Media.MediaType == "tv" {
			tvEntryIDs = append(tvEntryIDs, row.Entry.ID)
		} else {
			movieEntryIDs = append(movieEntryIDs, row.Entry.ID)
		}
	}
	enriched, err := batchStore.BatchEnrichEntries(ctx, tvEntryIDs, movieEntryIDs)
	if err != nil {
		return nil, err
	}

	items := make([]LibraryItemDetailResponse, len(rows))
	type lookupJob struct {
		index         int
		row           EntryWithMedia
		seasons       []SeasonProgress
		activePass    *RewatchPass
		rewatchRows   []RewatchEpisodeProgress
		checkWatching bool
	}
	jobs := make([]lookupJob, 0)
	for i, row := range rows {
		seasons := enriched.SeasonsByEntry[row.Entry.ID]
		watchedEpisodes := enriched.WatchedCountsByEntry[row.Entry.ID]
		movieRewatches := enriched.MovieRewatchesByEntry[row.Entry.ID]
		items[i] = detailResponse(row.Entry, row.Media, seasons, watchedEpisodes, movieRewatches)

		var activePassPtr *RewatchPass
		var rewatchRows []RewatchEpisodeProgress
		if pass, ok := enriched.ActiveRewatchByEntry[row.Entry.ID]; ok {
			copied := pass
			activePassPtr = &copied
			rewatchRows = enriched.RewatchEpisodesByPass[pass.ID]
		}
		checkWatching := row.Media.MediaType == "tv" && row.Entry.Status == "watching"
		if checkWatching || activePassPtr != nil {
			jobs = append(jobs, lookupJob{
				index:         i,
				row:           row,
				seasons:       seasons,
				activePass:    activePassPtr,
				rewatchRows:   rewatchRows,
				checkWatching: checkWatching,
			})
		}
	}

	if len(jobs) == 0 {
		return items, nil
	}

	workerCount := min(len(jobs), maxConcurrentShowLookups)
	jobCh := make(chan lookupJob, len(jobs))
	for _, job := range jobs {
		jobCh <- job
	}
	close(jobCh)

	var (
		mu       sync.Mutex
		firstErr error
		wg       sync.WaitGroup
	)
	for w := 0; w < workerCount; w++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for job := range jobCh {
				if ctx.Err() != nil {
					return
				}
				if job.checkWatching {
					hasEpisode, err := s.hasUnwatchedAiredEpisodeWithSeasons(ctx, job.row.Entry, job.row.Media, job.seasons)
					if err != nil {
						mu.Lock()
						if firstErr == nil {
							firstErr = err
						}
						mu.Unlock()
						continue
					}
					items[job.index].HasUnwatchedAiredEpisode = hasEpisode
				}
				if job.activePass != nil {
					summary := s.buildActiveRewatchSummary(ctx, int(job.row.Media.TMDBID), *job.activePass, job.seasons, job.rewatchRows)
					items[job.index].ActiveRewatch = summary
				}
			}
		}()
	}
	wg.Wait()
	if firstErr != nil {
		return nil, firstErr
	}
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	return items, nil
}

func (s *Service) hasUnwatchedAiredEpisodeWithSeasons(ctx context.Context, entry Entry, media Media, seasons []SeasonProgress) (*bool, error) {
	if media.MediaType != "tv" || entry.Status != "watching" {
		return nil, nil
	}
	next, ok, err := s.findNextAiredEpisodeWithSeasons(ctx, entry.ID, int(media.TMDBID), media.Variant, seasons)
	if err != nil {
		return nil, err
	}
	hasEpisode := ok && next != nil
	return &hasEpisode, nil
}

func (s *Service) buildActiveRewatchSummary(ctx context.Context, tmdbID int, activePass RewatchPass, seasons []SeasonProgress, rows []RewatchEpisodeProgress) *ActiveRewatchSummary {
	if activePass.SeasonNumber == nil {
		return nil
	}
	seasonNumber := *activePass.SeasonNumber
	var totalEpisodeCount *int
	for i := range seasons {
		if seasons[i].SeasonNumber == seasonNumber && seasons[i].TotalEpisodeCount != nil && *seasons[i].TotalEpisodeCount > 0 {
			total := *seasons[i].TotalEpisodeCount
			totalEpisodeCount = &total
			break
		}
	}
	watched := make(map[int]bool, len(rows))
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
	}
}
