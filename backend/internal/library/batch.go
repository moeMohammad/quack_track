package library

import (
	"context"
	"quacktrack/backend/internal/timefmt"
	"sync"
)

type EntryWithMedia struct {
	Entry Entry
	Media Media
}

type BatchEntryEnrichment struct {
	SeasonsByEntry         map[string][]SeasonProgress
	WatchedCountsByEntry   map[string]int
	MovieRewatchesByEntry  map[string]int
	SeasonRewatchesByEntry map[string]map[int]int
	ActiveRewatchByEntry   map[string]RewatchPass
	RewatchEpisodesByPass  map[string][]RewatchEpisodeProgress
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

// ListInProgressForUser returns only entries that are currently being watched
// or have an active season rewatch, avoiding full-library transfers on Home.
func (s *Service) ListInProgressForUser(ctx context.Context, userID string) ([]LibraryItemDetailResponse, error) {
	rows, err := s.store.ListEntriesWithMedia(ctx, userID, "", "", true)
	if err != nil {
		return nil, err
	}
	return s.enrichEntriesWithMedia(ctx, rows)
}

func (s *Service) enrichEntriesWithMedia(ctx context.Context, rows []EntryWithMedia) ([]LibraryItemDetailResponse, error) {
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
	enriched, err := s.store.BatchEnrichEntries(ctx, tvEntryIDs, movieEntryIDs)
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
		for i := range seasons {
			seasons[i].Rewatches += enriched.SeasonRewatchesByEntry[row.Entry.ID][seasons[i].SeasonNumber]
		}
		watchedEpisodes := enriched.WatchedCountsByEntry[row.Entry.ID]
		movieRewatches := enriched.MovieRewatchesByEntry[row.Entry.ID]
		items[i] = detailResponse(row.Entry, row.Media, seasons, watchedEpisodes, movieRewatches)

		var activePassPtr *RewatchPass
		var rewatchRows []RewatchEpisodeProgress
		if pass, ok := enriched.ActiveRewatchByEntry[row.Entry.ID]; ok {
			activePassPtr = &pass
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
	for range workerCount {
		wg.Go(func() {
			for job := range jobCh {
				if ctx.Err() != nil {
					return
				}
				if job.checkWatching {
					_, hasEpisode, err := s.findNextAiredEpisodeWithSeasons(ctx, job.row.Entry.ID, int(job.row.Media.TMDBID), job.row.Media.Variant, job.seasons)
					if err != nil {
						mu.Lock()
						if firstErr == nil {
							firstErr = err
						}
						mu.Unlock()
						continue
					}
					items[job.index].HasUnwatchedAiredEpisode = &hasEpisode
					items[job.index].AiredSeasonCount = s.airedSeasonCount(ctx, job.row.Media)
				}
				if job.activePass != nil {
					summary := s.buildActiveRewatchSummary(ctx, int(job.row.Media.TMDBID), *job.activePass, job.seasons, job.rewatchRows)
					items[job.index].ActiveRewatch = summary
				}
			}
		})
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

func (s *Service) airedSeasonCount(ctx context.Context, media Media) *int {
	if media.Variant == "specials" {
		return nil
	}
	detail, err := s.catalog.MediaMetadata(ctx, "tv", int(media.TMDBID))
	if err != nil {
		return nil
	}
	count := 0
	for _, season := range detail.Seasons {
		if season.SeasonNumber > 0 && isReleasedDate(season.AirDate) {
			count++
		}
	}
	return &count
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
			nextEpisodeNumber = &episodeNumber
			break
		}
	}
	if nextEpisodeNumber == nil && len(catalogEpisodes) == 0 && totalEpisodeCount != nil {
		for episodeNumber := 1; episodeNumber <= *totalEpisodeCount; episodeNumber++ {
			if !watched[episodeNumber] {
				nextEpisodeNumber = &episodeNumber
				break
			}
		}
	}
	return &ActiveRewatchSummary{
		SeasonNumber:        seasonNumber,
		NextEpisodeNumber:   nextEpisodeNumber,
		WatchedEpisodeCount: len(watched),
		TotalEpisodeCount:   totalEpisodeCount,
		StartedAt:           timefmt.RFC3339Pointer(&activePass.StartedAt),
	}
}
