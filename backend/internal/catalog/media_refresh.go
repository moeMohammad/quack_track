package catalog

import (
	"context"
	"encoding/json"
	"errors"
	"math"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	mediaSyncCacheTTL          = 15 * time.Minute
	maxConcurrentMediaRefresh  = 4
	defaultMediaRefreshLimit   = 40
	defaultMediaRefreshStaleBy = 7 * 24 * time.Hour
)

type mediaArtworkBatchRefresher interface {
	SyncMediaArtworkBatch(ctx context.Context, items []MediaArtworkSync) error
}

type StaleMediaStore interface {
	ListStaleMedia(ctx context.Context, staleBefore time.Time, limit int) ([]StaleMediaRef, error)
	SyncMediaAndMarkChecked(ctx context.Context, mediaType string, tmdbID int64, variant string, detail MediaDetail) error
	MarkMediaMetadataSynced(ctx context.Context, mediaType string, tmdbID int64, variant string) error
}

type artworkSyncEntry struct {
	poster   string
	backdrop string
}

// SpecialsMetadata returns lightweight TMDB metadata for Season 0 (Specials)
// using BasicMediaDetail without triggering community-stats DB queries.
func (s *Service) SpecialsMetadata(ctx context.Context, tmdbID int) (MediaDetail, error) {
	payload, err := s.rawBasicMediaDetail(ctx, "tv", tmdbID)
	if err != nil {
		return MediaDetail{}, err
	}
	var root tmdbMediaDetail
	if err := json.Unmarshal(payload, &root); err != nil {
		return MediaDetail{}, err
	}
	detail, ok := mapSpecialsDetail(root)
	if !ok {
		return MediaDetail{}, NotFoundError{Resource: "Specials"}
	}
	return detail, nil
}

// RefreshStaleMedia refreshes a bounded batch of cached public.media rows
// whose metadata has not been verified against TMDB within staleAfter.
// Existing rows are updated in place; missing TMDB titles are marked checked
// so they do not clog subsequent batches, and HTTP 429 halts the batch early.
func (s *Service) RefreshStaleMedia(ctx context.Context, store StaleMediaStore, staleAfter time.Duration, limit int) (RefreshMediaResult, error) {
	if store == nil {
		return RefreshMediaResult{}, nil
	}
	if staleAfter <= 0 {
		staleAfter = defaultMediaRefreshStaleBy
	}
	if limit <= 0 {
		limit = defaultMediaRefreshLimit
	}
	refs, err := store.ListStaleMedia(ctx, time.Now().UTC().Add(-staleAfter), limit)
	if err != nil {
		return RefreshMediaResult{}, err
	}
	if len(refs) == 0 {
		return RefreshMediaResult{}, nil
	}

	batchCtx, cancelBatch := context.WithCancel(ctx)
	defer cancelBatch()

	var (
		mu     sync.Mutex
		result RefreshMediaResult
		wg     sync.WaitGroup
		sem    = make(chan struct{}, maxConcurrentMediaRefresh)
	)

	for _, ref := range refs {
		if batchCtx.Err() != nil {
			break
		}
		wg.Add(1)
		sem <- struct{}{}
		go func(ref StaleMediaRef) {
			defer wg.Done()
			defer func() { <-sem }()

			if batchCtx.Err() != nil {
				return
			}
			var (
				detail MediaDetail
				err    error
			)
			if ref.Variant == "specials" {
				detail, err = s.SpecialsMetadata(batchCtx, int(ref.TMDBID))
			} else {
				detail, err = s.MediaMetadata(batchCtx, ref.MediaType, int(ref.TMDBID))
			}
			if err != nil {
				if isMediaNotFoundError(err) {
					if markErr := store.MarkMediaMetadataSynced(batchCtx, ref.MediaType, ref.TMDBID, ref.Variant); markErr == nil {
						mu.Lock()
						result.NotFound++
						mu.Unlock()
						return
					}
				}
				var apiErr APIError
				if errors.As(err, &apiErr) && apiErr.StatusCode == http.StatusTooManyRequests {
					cancelBatch()
				}
				mu.Lock()
				result.Failed++
				mu.Unlock()
				return
			}

			if err := store.SyncMediaAndMarkChecked(batchCtx, ref.MediaType, ref.TMDBID, ref.Variant, detail); err != nil {
				mu.Lock()
				result.Failed++
				mu.Unlock()
				return
			}

			cacheKey := ref.MediaType + ":" + strconv.FormatInt(ref.TMDBID, 10) + ":" + ref.Variant
			s.mediaSyncCache.set(cacheKey, mediaSyncFingerprint(detail), mediaSyncCacheTTL)
			if ref.Variant == "main" {
				s.recordArtworkSync(ref.MediaType, ref.TMDBID, detail.PosterPath, detail.BackdropPath)
			}

			mu.Lock()
			result.Checked++
			if !sameOptionalString(ref.PosterPath, detail.PosterPath) {
				result.PosterUpdated++
			}
			mu.Unlock()
		}(ref)
	}

	wg.Wait()
	return result, nil
}

// refreshCachedMedia is best-effort: a cache write failure must never fail
// the detail response. Identical metadata fingerprints are deduplicated in
// memory for mediaSyncCacheTTL so repeated page loads skip no-op DB updates.
func (s *Service) refreshCachedMedia(ctx context.Context, mediaType string, tmdbID int64, variant string, detail MediaDetail) {
	if s.mediaCache == nil {
		return
	}
	cacheKey := mediaType + ":" + strconv.FormatInt(tmdbID, 10) + ":" + variant
	fingerprint := mediaSyncFingerprint(detail)
	if last, ok := s.mediaSyncCache.get(cacheKey); ok && last == fingerprint {
		return
	}
	if err := s.mediaCache.SyncMedia(ctx, mediaType, tmdbID, variant, detail); err == nil {
		s.mediaSyncCache.set(cacheKey, fingerprint, mediaSyncCacheTTL)
		if variant == "main" {
			s.recordArtworkSync(mediaType, tmdbID, detail.PosterPath, detail.BackdropPath)
		}
	}
}

func (s *Service) refreshCachedArtworkFromSummaries(ctx context.Context, items []MediaSummary) {
	if len(items) == 0 {
		return
	}
	syncItems := make([]MediaArtworkSync, 0, len(items))
	for _, item := range items {
		if (item.MediaType != "movie" && item.MediaType != "tv") || item.ID <= 0 {
			continue
		}
		if item.PosterPath == nil && item.BackdropPath == nil {
			continue
		}
		syncItems = append(syncItems, MediaArtworkSync{
			MediaType:    item.MediaType,
			TMDBID:       int64(item.ID),
			PosterPath:   item.PosterPath,
			BackdropPath: item.BackdropPath,
		})
	}
	s.refreshCachedArtwork(ctx, syncItems)
}

func (s *Service) refreshCachedArtworkFromSearch(ctx context.Context, items []SearchResult) {
	if len(items) == 0 {
		return
	}
	syncItems := make([]MediaArtworkSync, 0, len(items))
	for _, item := range items {
		if item.ResultType != "media" || item.MediaType == nil || item.ID <= 0 || item.PosterPath == nil {
			continue
		}
		mediaType := *item.MediaType
		if mediaType != "movie" && mediaType != "tv" {
			continue
		}
		syncItems = append(syncItems, MediaArtworkSync{
			MediaType:  mediaType,
			TMDBID:     int64(item.ID),
			PosterPath: item.PosterPath,
		})
	}
	s.refreshCachedArtwork(ctx, syncItems)
}

func (s *Service) refreshCachedArtwork(ctx context.Context, items []MediaArtworkSync) {
	if s.mediaCache == nil || len(items) == 0 {
		return
	}
	batchRefresher, ok := s.mediaCache.(mediaArtworkBatchRefresher)
	if !ok {
		return
	}
	seen := make(map[string]struct{}, len(items))
	pending := make([]MediaArtworkSync, 0, len(items))
	for _, item := range items {
		key := item.MediaType + ":" + strconv.FormatInt(item.TMDBID, 10)
		if _, dup := seen[key]; dup {
			continue
		}
		poster := derefTrimmed(item.PosterPath)
		backdrop := derefTrimmed(item.BackdropPath)
		if poster == "" && backdrop == "" {
			continue
		}
		if cached, hit := s.artworkSyncCache.get(key); hit {
			posterMatch := poster == "" || cached.poster == poster
			backdropMatch := backdrop == "" || cached.backdrop == backdrop
			if posterMatch && backdropMatch {
				continue
			}
		}
		seen[key] = struct{}{}
		pending = append(pending, MediaArtworkSync{
			MediaType:    item.MediaType,
			TMDBID:       item.TMDBID,
			PosterPath:   stringPointer(poster),
			BackdropPath: stringPointer(backdrop),
		})
	}
	if len(pending) == 0 {
		return
	}
	if err := batchRefresher.SyncMediaArtworkBatch(ctx, pending); err == nil {
		for _, item := range pending {
			s.recordArtworkSync(item.MediaType, item.TMDBID, item.PosterPath, item.BackdropPath)
		}
	}
}

func (s *Service) recordArtworkSync(mediaType string, tmdbID int64, posterPath *string, backdropPath *string) {
	key := mediaType + ":" + strconv.FormatInt(tmdbID, 10)
	entry, _ := s.artworkSyncCache.get(key)
	if poster := derefTrimmed(posterPath); poster != "" {
		entry.poster = poster
	}
	if backdrop := derefTrimmed(backdropPath); backdrop != "" {
		entry.backdrop = backdrop
	}
	if entry.poster != "" || entry.backdrop != "" {
		s.artworkSyncCache.set(key, entry, mediaSyncCacheTTL)
	}
}

func mediaSyncFingerprint(detail MediaDetail) string {
	var b strings.Builder
	b.WriteString(strings.TrimSpace(detail.Title))
	b.WriteByte('\x00')
	b.WriteString(derefTrimmed(detail.ReleaseDate))
	b.WriteByte('\x00')
	if detail.ReleaseYear != nil {
		b.WriteString(strconv.Itoa(*detail.ReleaseYear))
	}
	b.WriteByte('\x00')
	b.WriteString(derefTrimmed(detail.PosterPath))
	b.WriteByte('\x00')
	b.WriteString(derefTrimmed(detail.BackdropPath))
	b.WriteByte('\x00')
	if detail.Rating10 != nil {
		rounded := math.Round(*detail.Rating10*10) / 10
		b.WriteString(strconv.FormatFloat(rounded, 'f', 1, 64))
	}
	b.WriteByte('\x00')
	b.WriteString(strings.Join(detail.Genres, ","))
	return b.String()
}

func isMediaNotFoundError(err error) bool {
	var notFound NotFoundError
	if errors.As(err, &notFound) {
		return true
	}
	var apiErr APIError
	return errors.As(err, &apiErr) && apiErr.StatusCode == http.StatusNotFound
}

func derefTrimmed(value *string) string {
	if value == nil {
		return ""
	}
	return strings.TrimSpace(*value)
}

func sameOptionalString(a *string, b *string) bool {
	return derefTrimmed(a) == derefTrimmed(b)
}
