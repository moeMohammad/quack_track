package com.quacktrack.service;

import com.quacktrack.dto.request.EpisodeProgressBatchRequest;
import com.quacktrack.dto.request.EpisodeProgressRequest;
import com.quacktrack.dto.request.LibraryItemRequest;
import com.quacktrack.dto.request.SeasonEntryRequest;
import com.quacktrack.dto.response.EpisodeProgressBatchResponse;
import com.quacktrack.dto.response.EpisodeProgressEntry;
import com.quacktrack.dto.response.EpisodeProgressItem;
import com.quacktrack.dto.response.EpisodeProgressResponse;
import com.quacktrack.dto.response.FavoriteResponse;
import com.quacktrack.dto.response.LibraryItemDetailResponse;
import com.quacktrack.dto.response.LibraryItemResponse;
import com.quacktrack.dto.response.LibraryStatusCountsResponse;
import com.quacktrack.dto.response.MediaSeasonResponse;
import com.quacktrack.dto.response.PagedResponse;
import com.quacktrack.dto.response.RewatchEpisodeProgressBatchResponse;
import com.quacktrack.dto.response.RewatchEpisodeProgressEntry;
import com.quacktrack.dto.response.RewatchPassResponse;
import com.quacktrack.dto.response.RewatchProgressResponse;
import com.quacktrack.dto.response.SeasonEntryResponse;
import com.quacktrack.dto.response.SeasonEpisodeResponse;
import com.quacktrack.entity.EpisodeProgressEntity;
import com.quacktrack.entity.LibraryEntryEntity;
import com.quacktrack.entity.MediaEntity;
import com.quacktrack.entity.RewatchEpisodeProgressEntity;
import com.quacktrack.entity.RewatchPassEntity;
import com.quacktrack.entity.SeasonProgressEntity;
import com.quacktrack.entity.enums.LibraryStatus;
import com.quacktrack.entity.enums.MediaKind;
import com.quacktrack.entity.enums.MediaVariant;
import com.quacktrack.entity.enums.RewatchScope;
import com.quacktrack.entity.enums.RewatchStatus;
import com.quacktrack.repository.EpisodeProgressRepository;
import com.quacktrack.repository.LibraryEntryRepository;
import com.quacktrack.repository.MediaRepository;
import com.quacktrack.repository.RewatchEpisodeProgressRepository;
import com.quacktrack.repository.RewatchPassRepository;
import com.quacktrack.repository.SeasonProgressRepository;
import jakarta.persistence.EntityManager;
import jakarta.persistence.PersistenceContext;
import org.springframework.jdbc.core.JdbcTemplate;
import java.math.BigDecimal;
import java.math.RoundingMode;
import java.time.LocalDate;
import java.time.OffsetDateTime;
import java.time.format.DateTimeParseException;
import java.util.ArrayList;
import java.util.Comparator;
import java.util.HashMap;
import java.util.HashSet;
import java.util.LinkedHashMap;
import java.util.List;
import java.util.Map;
import java.util.Objects;
import java.util.Optional;
import java.util.Set;
import java.util.UUID;
import java.util.stream.Collectors;
import org.springframework.beans.factory.annotation.Autowired;
import org.springframework.http.HttpStatus;
import org.springframework.stereotype.Service;
import org.springframework.transaction.annotation.Transactional;
import org.springframework.web.server.ResponseStatusException;
import tools.jackson.databind.JsonNode;
import tools.jackson.databind.ObjectMapper;

@Service
public class LibraryService {

    private static final ObjectMapper JSON = new ObjectMapper();

    private final MediaCatalogService mediaCatalogService;
    private final MediaRepository mediaRepository;
    private final LibraryEntryRepository libraryEntryRepository;
    private final EpisodeProgressRepository episodeProgressRepository;
    private final SeasonProgressRepository seasonProgressRepository;
    private final RewatchPassRepository rewatchPassRepository;
    private final RewatchEpisodeProgressRepository rewatchEpisodeProgressRepository;
    private final ActivityPostService activityPostService;
    private final CatalogService catalogService;
    private final TmdbGateway tmdbGateway;
    private final JdbcTemplate jdbcTemplate;

    @PersistenceContext
    private EntityManager entityManager;

    @Autowired
    public LibraryService(
            MediaCatalogService mediaCatalogService,
            MediaRepository mediaRepository,
            LibraryEntryRepository libraryEntryRepository,
            EpisodeProgressRepository episodeProgressRepository,
            SeasonProgressRepository seasonProgressRepository,
            RewatchPassRepository rewatchPassRepository,
            RewatchEpisodeProgressRepository rewatchEpisodeProgressRepository,
            ActivityPostService activityPostService,
            CatalogService catalogService,
            TmdbGateway tmdbGateway,
            JdbcTemplate jdbcTemplate
    ) {
        this.mediaCatalogService = mediaCatalogService;
        this.mediaRepository = mediaRepository;
        this.libraryEntryRepository = libraryEntryRepository;
        this.episodeProgressRepository = episodeProgressRepository;
        this.seasonProgressRepository = seasonProgressRepository;
        this.rewatchPassRepository = rewatchPassRepository;
        this.rewatchEpisodeProgressRepository = rewatchEpisodeProgressRepository;
        this.activityPostService = activityPostService;
        this.catalogService = catalogService;
        this.tmdbGateway = tmdbGateway;
        this.jdbcTemplate = jdbcTemplate;
    }

    public LibraryService(
            MediaCatalogService mediaCatalogService,
            MediaRepository mediaRepository,
            LibraryEntryRepository libraryEntryRepository,
            EpisodeProgressRepository episodeProgressRepository,
            SeasonProgressRepository seasonProgressRepository,
            ActivityPostService activityPostService,
            CatalogService catalogService,
            TmdbGateway tmdbGateway,
            JdbcTemplate jdbcTemplate
    ) {
        this(
                mediaCatalogService,
                mediaRepository,
                libraryEntryRepository,
                episodeProgressRepository,
                seasonProgressRepository,
                null,
                null,
                activityPostService,
                catalogService,
                tmdbGateway,
                jdbcTemplate
        );
    }

    @Transactional(readOnly = true)
    public LibraryItemResponse getLibraryItem(UUID userId, String mediaType, long tmdbId) {
        return getLibraryItem(userId, mediaType, tmdbId, MediaVariant.main.name());
    }

    @Transactional(readOnly = true)
    public LibraryItemResponse getLibraryItem(UUID userId, String mediaType, long tmdbId, String rawVariant) {
        MediaKind kind = parseMediaKind(mediaType);
        MediaVariant variant = parseMediaVariant(rawVariant);
        Optional<MediaEntity> media = findMedia(kind, tmdbId, variant);
        if (media.isEmpty()) {
            return emptyLibraryResponse(mediaType, tmdbId, variant);
        }
        Optional<LibraryEntryEntity> entry = libraryEntryRepository.findByUserIdAndMediaId(userId, media.get().getId());
        return entry
                .map(e -> toLibraryResponse(mediaType, tmdbId, variant, e))
                .orElseGet(() -> emptyLibraryResponse(mediaType, tmdbId, variant));
    }

    @Transactional
    public LibraryItemResponse upsertLibraryItem(
            UUID userId, String mediaType, long tmdbId, LibraryItemRequest request) {
        return upsertLibraryItem(userId, mediaType, tmdbId, request, MediaVariant.main.name());
    }

    @Transactional
    public LibraryItemResponse upsertLibraryItem(
            UUID userId, String mediaType, long tmdbId, LibraryItemRequest request, String rawVariant) {
        MediaKind kind = parseMediaKind(mediaType);
        MediaVariant variant = parseMediaVariant(rawVariant);
        LibraryStatus requestedStatus = parseStatus(request.status());
        MediaEntity media = resolveOrCreate(kind, tmdbId, variant);
        Optional<LibraryEntryEntity> existing = libraryEntryRepository.findByUserIdAndMediaId(userId, media.getId());

        LibraryStatus newStatus = requestedStatus;
        if (newStatus == null) {
            if (existing.isPresent()) {
                newStatus = existing.get().getStatus();
            } else if (kind == MediaKind.movie && request.score() != null) {
                newStatus = LibraryStatus.completed;
            } else if (kind == MediaKind.tv && request.score() != null) {
                newStatus = LibraryStatus.watching;
            } else {
                throw new ResponseStatusException(HttpStatus.BAD_REQUEST, "status is required");
            }
        }
        LibraryStatus previousStatus = existing.map(LibraryEntryEntity::getStatus).orElse(null);
        boolean statusChanged = previousStatus != newStatus;

        if (kind == MediaKind.movie && newStatus == LibraryStatus.watching) {
            throw new ResponseStatusException(
                    HttpStatus.BAD_REQUEST,
                    "Movies do not support 'watching' — use planning or completed"
            );
        }
        if (statusChanged && newStatus == LibraryStatus.completed) {
            requireFullyReleased(kind, (int) tmdbId);
        }
        if (request.score() != null) {
            requireMediaRateable(kind, (int) tmdbId, variant);
        }

        LibraryStatus statusForNewEntry = newStatus;
        LibraryEntryEntity entry = existing.orElseGet(
                () -> new LibraryEntryEntity(userId, media.getId(), statusForNewEntry));

        entry.setStatus(newStatus);

        if (request.score() != null) {
            entry.setScore(BigDecimal.valueOf(request.score()).setScale(1, RoundingMode.HALF_UP));
        }
        OffsetDateTime parsedStart = parseDateTime(request.startedAt());
        if (parsedStart != null) {
            entry.setStartedAt(parsedStart);
        } else if (entry.getStartedAt() == null && newStatus == LibraryStatus.watching) {
            entry.setStartedAt(OffsetDateTime.now());
        }
        OffsetDateTime parsedCompleted = parseDateTime(request.completedAt());
        if (newStatus == LibraryStatus.completed) {
            if (parsedCompleted != null) {
                entry.setCompletedAt(parsedCompleted);
            } else if (entry.getCompletedAt() == null) {
                entry.setCompletedAt(OffsetDateTime.now());
            }
            if (
                    entry.getStartedAt() != null &&
                    entry.getCompletedAt() != null &&
                    entry.getCompletedAt().isBefore(entry.getStartedAt())
            ) {
                entry.setStartedAt(entry.getCompletedAt());
            }
        } else if (entry.getCompletedAt() != null) {
            entry.setCompletedAt(null);
        }
        entry.setLastInteractedAt(OffsetDateTime.now());

        LibraryEntryEntity saved = libraryEntryRepository.save(entry);

        if (newStatus == LibraryStatus.completed && kind == MediaKind.tv) {
            if (variant == MediaVariant.specials) {
                silentlyCompleteSpecials(saved, (int) tmdbId);
            } else {
                silentlyCompleteEverySeason(saved, (int) tmdbId);
            }
        }

        if (statusChanged) {
            activityPostService.postLibraryStatusChange(userId, media, saved, previousStatus, newStatus);
        }

        return toLibraryResponse(mediaType, tmdbId, variant, saved);
    }

    /**
     * Bulk-marks every episode of every season as watched and flips every
     * season_progress row to completed, without emitting per-season or
     * per-episode posts. Uses one TMDB detail call (the season endpoints
     * are not needed since the show detail already carries each season's
     * episode_count) and batched JDBC upserts to keep a 200-episode show
     * under ~half a second.
     */
    private void silentlyCompleteEverySeason(LibraryEntryEntity entry, int tmdbId) {
        com.quacktrack.dto.response.MediaDetailResponse detail;
        try {
            detail = catalogService.getMediaDetail("tv", tmdbId);
        } catch (RuntimeException ex) {
            return;
        }
        List<MediaSeasonResponse> seasons = detail.seasons().stream()
                .filter(LibraryService::isNormalSeason)
                .toList();
        if (seasons.isEmpty()) return;

        // Flush pending JPA writes (the library_entry + media rows created
        // earlier in this transaction) so the DB triggers fired by our
        // JdbcTemplate batch can see them.
        entityManager.flush();

        OffsetDateTime now = OffsetDateTime.now();
        java.sql.Timestamp ts = java.sql.Timestamp.from(now.toInstant());

        List<Object[]> episodeBatch = new java.util.ArrayList<>();
        for (var season : seasons) {
            int seasonNumber = season.seasonNumber();
            for (int ep = 1; ep <= season.episodeCount(); ep++) {
                episodeBatch.add(new Object[]{
                        UUID.randomUUID(),
                        entry.getId(),
                        seasonNumber,
                        ep,
                        true,  // watched
                        1,     // watch_count
                        ts, ts, ts, ts
                });
            }
        }

        if (!episodeBatch.isEmpty()) {
            jdbcTemplate.batchUpdate(
                    """
                    insert into public.episode_progress (
                        id, library_entry_id, season_number, episode_number,
                        watched, watch_count,
                        first_watched_at, last_watched_at, created_at, updated_at
                    )
                    values (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
                    on conflict (library_entry_id, season_number, episode_number)
                    do update set
                        watched = true,
                        watch_count = greatest(public.episode_progress.watch_count, 1),
                        first_watched_at = coalesce(
                            public.episode_progress.first_watched_at, excluded.first_watched_at),
                        last_watched_at = excluded.last_watched_at,
                        updated_at = now()
                    """,
                    episodeBatch
            );
        }

        List<Object[]> seasonBatch = new java.util.ArrayList<>();
        for (var season : seasons) {
            seasonBatch.add(new Object[]{
                    UUID.randomUUID(),
                    entry.getId(),
                    season.seasonNumber(),
                    "completed",
                    true,
                    season.episodeCount(),
                    season.episodeCount(),
                    ts, ts
            });
        }
        jdbcTemplate.batchUpdate(
                """
                insert into public.season_progress (
                    id, library_entry_id, season_number,
                    status, is_completed, watched_episode_count, total_episode_count,
                    created_at, updated_at
                )
                values (?, ?, ?, ?::public.library_status, ?, ?, ?, ?, ?)
                on conflict (library_entry_id, season_number)
                do update set
                    status = excluded.status,
                    is_completed = true,
                    watched_episode_count = coalesce(
                        excluded.watched_episode_count, public.season_progress.watched_episode_count),
                    total_episode_count = coalesce(
                        excluded.total_episode_count, public.season_progress.total_episode_count),
                    updated_at = now()
                """,
                seasonBatch
        );
    }

    @Transactional
    public void deleteLibraryItem(UUID userId, String mediaType, long tmdbId) {
        deleteLibraryItem(userId, mediaType, tmdbId, MediaVariant.main.name());
    }

    @Transactional
    public void deleteLibraryItem(UUID userId, String mediaType, long tmdbId, String rawVariant) {
        MediaKind kind = parseMediaKind(mediaType);
        MediaVariant variant = parseMediaVariant(rawVariant);
        Optional<MediaEntity> media = findMedia(kind, tmdbId, variant);
        if (media.isEmpty()) return;
        libraryEntryRepository.findByUserIdAndMediaId(userId, media.get().getId())
                .ifPresent(libraryEntryRepository::delete);
    }

    @Transactional
    public FavoriteResponse toggleFavorite(UUID userId, String mediaType, long tmdbId) {
        return toggleFavorite(userId, mediaType, tmdbId, MediaVariant.main.name());
    }

    @Transactional
    public FavoriteResponse toggleFavorite(UUID userId, String mediaType, long tmdbId, String rawVariant) {
        MediaKind kind = parseMediaKind(mediaType);
        MediaVariant variant = parseMediaVariant(rawVariant);
        MediaEntity media = resolveOrCreate(kind, tmdbId, variant);
        LibraryEntryEntity entry = libraryEntryRepository.findByUserIdAndMediaId(userId, media.getId())
                .orElseGet(() -> {
                    LibraryEntryEntity e = new LibraryEntryEntity(userId, media.getId(), LibraryStatus.planning);
                    e.setLastInteractedAt(OffsetDateTime.now());
                    LibraryEntryEntity saved = libraryEntryRepository.save(e);
                    activityPostService.postLibraryStatusChange(
                            userId, media, saved, null, LibraryStatus.planning);
                    return saved;
                });
        boolean favorite = !entry.isFavorite();
        OffsetDateTime now = OffsetDateTime.now();
        entry.setFavorite(favorite);
        entry.setFavoritedAt(favorite ? now : null);
        entry.setLastInteractedAt(now);
        LibraryEntryEntity saved = libraryEntryRepository.save(entry);
        return new FavoriteResponse(mediaType, tmdbId, saved.isFavorite(), variant.name());
    }

    @Transactional
    public RewatchPassResponse logMovieRewatch(UUID userId, String mediaType, long tmdbId) {
        MediaKind kind = parseMediaKind(mediaType);
        if (kind != MediaKind.movie) {
            throw new ResponseStatusException(HttpStatus.BAD_REQUEST, "Movie rewatches are movie-only");
        }
        MediaEntity media = mediaCatalogService.resolveOrCreate(kind, tmdbId);
        LibraryEntryEntity entry = libraryEntryRepository.findByUserIdAndMediaId(userId, media.getId())
                .orElseThrow(() -> new ResponseStatusException(
                        HttpStatus.BAD_REQUEST,
                        "Complete the movie before logging a rewatch"
                ));
        if (entry.getStatus() != LibraryStatus.completed) {
            throw new ResponseStatusException(
                    HttpStatus.BAD_REQUEST,
                    "Complete the movie before logging a rewatch"
            );
        }

        OffsetDateTime now = OffsetDateTime.now();
        RewatchPassEntity saved = rewatchPassRepository.save(
                RewatchPassEntity.completedMovie(entry.getId(), now));
        entry.setLastInteractedAt(now);
        libraryEntryRepository.save(entry);
        activityPostService.postMovieRewatched(userId, media, entry);
        int rewatches = movieRewatchCount(entry.getId());
        return new RewatchPassResponse(
                mediaType,
                tmdbId,
                saved.getScope().name(),
                null,
                saved.getStatus().name(),
                saved.getStartedAt() == null ? null : saved.getStartedAt().toString(),
                saved.getCompletedAt() == null ? null : saved.getCompletedAt().toString(),
                rewatches,
                rewatches
        );
    }

    @Transactional(readOnly = true)
    public RewatchProgressResponse getSeasonRewatch(
            UUID userId, String mediaType, long tmdbId, int seasonNumber) {
        return getSeasonRewatch(userId, mediaType, tmdbId, seasonNumber, MediaVariant.main.name());
    }

    @Transactional(readOnly = true)
    public RewatchProgressResponse getSeasonRewatch(
            UUID userId, String mediaType, long tmdbId, int seasonNumber, String rawVariant) {
        MediaKind kind = parseMediaKind(mediaType);
        MediaVariant variant = parseMediaVariant(rawVariant);
        final int effectiveSeasonNumber = normalizeSeasonForVariant(variant, seasonNumber);
        requireTv(kind);
        Optional<LibraryEntryEntity> entry = findEntry(userId, kind, tmdbId, variant);
        if (entry.isEmpty()) {
            return emptyRewatchProgress(mediaType, tmdbId, effectiveSeasonNumber);
        }
        Optional<RewatchPassEntity> active = findActiveSeasonRewatch(entry.get().getId(), effectiveSeasonNumber);
        return active
                .map(pass -> toRewatchProgressResponse(mediaType, tmdbId, entry.get(), pass))
                .orElseGet(() -> emptyRewatchProgressWithCounts(mediaType, tmdbId, effectiveSeasonNumber, entry.get()));
    }

    @Transactional
    public RewatchProgressResponse startSeasonRewatch(
            UUID userId, String mediaType, long tmdbId, int seasonNumber) {
        return startSeasonRewatch(userId, mediaType, tmdbId, seasonNumber, MediaVariant.main.name());
    }

    @Transactional
    public RewatchProgressResponse startSeasonRewatch(
            UUID userId, String mediaType, long tmdbId, int seasonNumber, String rawVariant) {
        MediaKind kind = parseMediaKind(mediaType);
        MediaVariant variant = parseMediaVariant(rawVariant);
        final int effectiveSeasonNumber = normalizeSeasonForVariant(variant, seasonNumber);
        requireTv(kind);
        MediaEntity media = resolveOrCreate(kind, tmdbId, variant);
        LibraryEntryEntity entry = libraryEntryRepository.findByUserIdAndMediaId(userId, media.getId())
                .orElseThrow(() -> new ResponseStatusException(
                        HttpStatus.BAD_REQUEST,
                        "Complete this season before starting a rewatch"
                ));
        requireCompletedSeason(entry.getId(), effectiveSeasonNumber);
        RewatchPassEntity pass = findActiveSeasonRewatch(entry.getId(), effectiveSeasonNumber)
                .orElseGet(() -> rewatchPassRepository.save(
                        RewatchPassEntity.activeSeason(entry.getId(), effectiveSeasonNumber)));
        entry.setLastInteractedAt(OffsetDateTime.now());
        libraryEntryRepository.save(entry);
        return toRewatchProgressResponse(mediaType, tmdbId, entry, pass);
    }

    @Transactional
    public RewatchEpisodeProgressEntry setRewatchEpisodeWatched(
            UUID userId,
            String mediaType,
            long tmdbId,
            int seasonNumber,
            int episodeNumber,
            EpisodeProgressRequest request
    ) {
        return setRewatchEpisodeWatched(userId, mediaType, tmdbId, seasonNumber, episodeNumber, request, MediaVariant.main.name());
    }

    @Transactional
    public RewatchEpisodeProgressEntry setRewatchEpisodeWatched(
            UUID userId,
            String mediaType,
            long tmdbId,
            int seasonNumber,
            int episodeNumber,
            EpisodeProgressRequest request,
            String rawVariant
    ) {
        MediaKind kind = parseMediaKind(mediaType);
        MediaVariant variant = parseMediaVariant(rawVariant);
        final int effectiveSeasonNumber = normalizeSeasonForVariant(variant, seasonNumber);
        requireTv(kind);
        if (request.watched()) {
            requireEpisodeAired((int) tmdbId, effectiveSeasonNumber, episodeNumber);
        }
        MediaEntity media = resolveOrCreate(kind, tmdbId, variant);
        LibraryEntryEntity entry = libraryEntryRepository.findByUserIdAndMediaId(userId, media.getId())
                .orElseThrow(() -> new ResponseStatusException(
                        HttpStatus.BAD_REQUEST,
                        "Start a season rewatch before marking rewatched episodes"
                ));
        RewatchPassEntity pass = findActiveSeasonRewatch(entry.getId(), effectiveSeasonNumber)
                .orElseThrow(() -> new ResponseStatusException(
                        HttpStatus.BAD_REQUEST,
                        "Start a season rewatch before marking rewatched episodes"
                ));

        RewatchEpisodeProgressEntity row = rewatchEpisodeProgressRepository
                .findByRewatchPassIdAndSeasonNumberAndEpisodeNumber(
                        pass.getId(), effectiveSeasonNumber, episodeNumber)
                .orElseGet(() -> new RewatchEpisodeProgressEntity(
                        pass.getId(), effectiveSeasonNumber, episodeNumber));
        boolean wasWatched = row.isWatched();
        OffsetDateTime now = OffsetDateTime.now();
        if (request.watched()) {
            row.markWatched(now);
        } else {
            row.markUnwatched();
        }
        rewatchEpisodeProgressRepository.save(row);
        entry.setLastInteractedAt(now);
        libraryEntryRepository.save(entry);

        if (!wasWatched && request.watched()) {
            activityPostService.postEpisodeRewatched(userId, media, entry, effectiveSeasonNumber, episodeNumber);
        }

        boolean passCompleted = request.watched()
                && maybeCompleteSeasonRewatch(userId, media, entry, pass, (int) tmdbId, effectiveSeasonNumber);
        int seasonRewatches = seasonRewatchCount(entry.getId(), effectiveSeasonNumber);
        int showRewatches = showRewatchCount(entry.getId(), (int) tmdbId);
        return new RewatchEpisodeProgressEntry(
                mediaType,
                tmdbId,
                effectiveSeasonNumber,
                episodeNumber,
                request.watched(),
                passCompleted,
                seasonRewatches,
                showRewatches
        );
    }

    @Transactional
    public RewatchEpisodeProgressBatchResponse setRewatchEpisodeWatchedBatch(
            UUID userId,
            String mediaType,
            long tmdbId,
            int seasonNumber,
            EpisodeProgressBatchRequest request
    ) {
        return setRewatchEpisodeWatchedBatch(userId, mediaType, tmdbId, seasonNumber, request, MediaVariant.main.name());
    }

    @Transactional
    public RewatchEpisodeProgressBatchResponse setRewatchEpisodeWatchedBatch(
            UUID userId,
            String mediaType,
            long tmdbId,
            int seasonNumber,
            EpisodeProgressBatchRequest request,
            String rawVariant
    ) {
        MediaKind kind = parseMediaKind(mediaType);
        MediaVariant variant = parseMediaVariant(rawVariant);
        final int effectiveSeasonNumber = normalizeSeasonForVariant(variant, seasonNumber);
        requireTv(kind);
        MediaEntity media = resolveOrCreate(kind, tmdbId, variant);
        LibraryEntryEntity entry = libraryEntryRepository.findByUserIdAndMediaId(userId, media.getId())
                .orElseThrow(() -> new ResponseStatusException(
                        HttpStatus.BAD_REQUEST,
                        "Start a season rewatch before marking rewatched episodes"
                ));
        RewatchPassEntity pass = findActiveSeasonRewatch(entry.getId(), effectiveSeasonNumber)
                .orElseThrow(() -> new ResponseStatusException(
                        HttpStatus.BAD_REQUEST,
                        "Start a season rewatch before marking rewatched episodes"
                ));

        List<SeasonEpisodeResponse> seasonEpisodes = seasonEpisodesOrEmpty((int) tmdbId, effectiveSeasonNumber);
        Map<Integer, Boolean> requestedChanges = normalizedChanges(request);
        Map<Integer, Boolean> accepted = new LinkedHashMap<>();
        List<Integer> rejected = new ArrayList<>();
        List<Integer> newlyWatched = new ArrayList<>();
        OffsetDateTime now = OffsetDateTime.now();

        for (var change : requestedChanges.entrySet()) {
            int episodeNumber = change.getKey();
            boolean watched = change.getValue();
            if (episodeNumber <= 0 || (watched && isKnownUnairedEpisode(seasonEpisodes, episodeNumber))) {
                rejected.add(episodeNumber);
                continue;
            }
            RewatchEpisodeProgressEntity row = rewatchEpisodeProgressRepository
                .findByRewatchPassIdAndSeasonNumberAndEpisodeNumber(
                            pass.getId(), effectiveSeasonNumber, episodeNumber)
                    .orElseGet(() -> new RewatchEpisodeProgressEntity(
                            pass.getId(), effectiveSeasonNumber, episodeNumber));
            boolean wasWatched = row.isWatched();
            if (watched) {
                row.markWatched(now);
            } else {
                row.markUnwatched();
            }
            rewatchEpisodeProgressRepository.save(row);
            accepted.put(episodeNumber, watched);
            if (!wasWatched && watched) {
                newlyWatched.add(episodeNumber);
            }
        }

        entry.setLastInteractedAt(now);
        libraryEntryRepository.save(entry);

        String activitySummary = null;
        if (!newlyWatched.isEmpty()) {
            activitySummary = activityPostService.postEpisodesRewatched(
                    userId, media, entry, effectiveSeasonNumber, newlyWatched);
        }
        boolean passCompleted = !newlyWatched.isEmpty()
                && maybeCompleteSeasonRewatch(userId, media, entry, pass, (int) tmdbId, effectiveSeasonNumber);
        int seasonRewatches = seasonRewatchCount(entry.getId(), effectiveSeasonNumber);
        int showRewatches = showRewatchCount(entry.getId(), (int) tmdbId);
        List<RewatchEpisodeProgressEntry> acceptedEntries = accepted.entrySet().stream()
                .map(change -> new RewatchEpisodeProgressEntry(
                        mediaType,
                        tmdbId,
                        effectiveSeasonNumber,
                        change.getKey(),
                        change.getValue(),
                        passCompleted,
                        seasonRewatches,
                        showRewatches
                ))
                .toList();
        return new RewatchEpisodeProgressBatchResponse(
                mediaType,
                tmdbId,
                seasonNumber,
                acceptedEntries,
                rejected,
                passCompleted,
                seasonRewatches,
                showRewatches,
                activitySummary
        );
    }

    @Transactional(readOnly = true)
    public EpisodeProgressResponse getEpisodeProgress(
            UUID userId, String mediaType, long tmdbId, int seasonNumber) {
        return getEpisodeProgress(userId, mediaType, tmdbId, seasonNumber, MediaVariant.main.name());
    }

    @Transactional(readOnly = true)
    public EpisodeProgressResponse getEpisodeProgress(
            UUID userId, String mediaType, long tmdbId, int seasonNumber, String rawVariant) {
        MediaKind kind = parseMediaKind(mediaType);
        MediaVariant variant = parseMediaVariant(rawVariant);
        final int effectiveSeasonNumber = normalizeSeasonForVariant(variant, seasonNumber);
        requireTv(kind);
        Optional<LibraryEntryEntity> entry = findEntry(userId, kind, tmdbId, variant);
        if (entry.isEmpty()) {
            return new EpisodeProgressResponse(mediaType, tmdbId, effectiveSeasonNumber, List.of());
        }
        List<EpisodeProgressItem> items = episodeProgressRepository
                .findByLibraryEntryIdAndSeasonNumber(entry.get().getId(), effectiveSeasonNumber)
                .stream()
                .map(ep -> new EpisodeProgressItem(ep.getEpisodeNumber(), ep.isWatched()))
                .toList();
        return new EpisodeProgressResponse(mediaType, tmdbId, effectiveSeasonNumber, items);
    }

    @Transactional
    public EpisodeProgressEntry setEpisodeWatched(
            UUID userId,
            String mediaType,
            long tmdbId,
            int seasonNumber,
            int episodeNumber,
            EpisodeProgressRequest request
    ) {
        return setEpisodeWatched(userId, mediaType, tmdbId, seasonNumber, episodeNumber, request, MediaVariant.main.name());
    }

    @Transactional
    public EpisodeProgressEntry setEpisodeWatched(
            UUID userId,
            String mediaType,
            long tmdbId,
            int seasonNumber,
            int episodeNumber,
            EpisodeProgressRequest request,
            String rawVariant
    ) {
        MediaKind kind = parseMediaKind(mediaType);
        MediaVariant variant = parseMediaVariant(rawVariant);
        final int effectiveSeasonNumber = normalizeSeasonForVariant(variant, seasonNumber);
        requireTv(kind);
        if (request.watched()) {
            requireEpisodeAired((int) tmdbId, effectiveSeasonNumber, episodeNumber);
        }
        MediaEntity media = resolveOrCreate(kind, tmdbId, variant);
        LibraryEntryEntity entry = libraryEntryRepository.findByUserIdAndMediaId(userId, media.getId())
                .orElseGet(() -> {
                    LibraryEntryEntity e = new LibraryEntryEntity(userId, media.getId(), LibraryStatus.watching);
                    e.setStartedAt(OffsetDateTime.now());
                    e.setLastInteractedAt(OffsetDateTime.now());
                    LibraryEntryEntity saved = libraryEntryRepository.save(e);
                    activityPostService.postLibraryStatusChange(
                            userId, media, saved, null, LibraryStatus.watching);
                    return saved;
                });

        EpisodeProgressEntity ep = episodeProgressRepository
                .findByLibraryEntryIdAndSeasonNumberAndEpisodeNumber(
                        entry.getId(), effectiveSeasonNumber, episodeNumber)
                .orElseGet(() -> new EpisodeProgressEntity(entry.getId(), effectiveSeasonNumber, episodeNumber));

        boolean wasWatched = ep.isWatched();
        ep.setWatched(request.watched());
        OffsetDateTime now = OffsetDateTime.now();
        if (request.watched()) {
            if (ep.getFirstWatchedAt() == null) ep.setFirstWatchedAt(now);
            ep.setLastWatchedAt(now);
            ep.setWatchCount(ep.getWatchCount() + (wasWatched ? 0 : 1));
        }
        episodeProgressRepository.save(ep);

        // If the user is actively marking episodes, the show is now being
        // watched. Promote the show and season silently; the per-episode post
        // is enough, without an extra "Started watching" post.
        if (request.watched() && !wasWatched) {
            promoteShowToWatching(entry, now);
            promoteSeasonToWatching(entry.getId(), effectiveSeasonNumber);
        }

        entry.setLastInteractedAt(now);
        libraryEntryRepository.save(entry);

        if (!wasWatched && request.watched()) {
            boolean seasonJustCompleted = maybeCompleteSeason(
                    userId, media, entry, (int) tmdbId, effectiveSeasonNumber);
            if (!seasonJustCompleted) {
                activityPostService.postEpisodeWatched(
                        userId, media, entry, effectiveSeasonNumber, episodeNumber);
            }
        }

        return new EpisodeProgressEntry(mediaType, tmdbId, effectiveSeasonNumber, episodeNumber, request.watched());
    }

    @Transactional
    public EpisodeProgressBatchResponse setEpisodeWatchedBatch(
            UUID userId,
            String mediaType,
            long tmdbId,
            int seasonNumber,
            EpisodeProgressBatchRequest request
    ) {
        return setEpisodeWatchedBatch(userId, mediaType, tmdbId, seasonNumber, request, MediaVariant.main.name());
    }

    @Transactional
    public EpisodeProgressBatchResponse setEpisodeWatchedBatch(
            UUID userId,
            String mediaType,
            long tmdbId,
            int seasonNumber,
            EpisodeProgressBatchRequest request,
            String rawVariant
    ) {
        MediaKind kind = parseMediaKind(mediaType);
        MediaVariant variant = parseMediaVariant(rawVariant);
        final int effectiveSeasonNumber = normalizeSeasonForVariant(variant, seasonNumber);
        requireTv(kind);
        List<SeasonEpisodeResponse> seasonEpisodes = seasonEpisodesOrEmpty((int) tmdbId, effectiveSeasonNumber);
        MediaEntity media = resolveOrCreate(kind, tmdbId, variant);
        LibraryEntryEntity entry = libraryEntryRepository.findByUserIdAndMediaId(userId, media.getId())
                .orElseGet(() -> {
                    OffsetDateTime now = OffsetDateTime.now();
                    LibraryEntryEntity e = new LibraryEntryEntity(userId, media.getId(), LibraryStatus.watching);
                    e.setStartedAt(now);
                    e.setLastInteractedAt(now);
                    LibraryEntryEntity saved = libraryEntryRepository.save(e);
                    activityPostService.postLibraryStatusChange(
                            userId, media, saved, null, LibraryStatus.watching);
                    return saved;
                });

        Map<Integer, Boolean> requestedChanges = normalizedChanges(request);
        List<EpisodeProgressEntry> accepted = new ArrayList<>();
        List<Integer> rejected = new ArrayList<>();
        List<Integer> newlyWatched = new ArrayList<>();
        OffsetDateTime now = OffsetDateTime.now();

        for (var change : requestedChanges.entrySet()) {
            int episodeNumber = change.getKey();
            boolean watched = change.getValue();
            if (episodeNumber <= 0 || (watched && isKnownUnairedEpisode(seasonEpisodes, episodeNumber))) {
                rejected.add(episodeNumber);
                continue;
            }

            EpisodeProgressEntity ep = episodeProgressRepository
                .findByLibraryEntryIdAndSeasonNumberAndEpisodeNumber(
                            entry.getId(), effectiveSeasonNumber, episodeNumber)
                    .orElseGet(() -> new EpisodeProgressEntity(entry.getId(), effectiveSeasonNumber, episodeNumber));
            boolean wasWatched = ep.isWatched();
            ep.setWatched(watched);
            if (watched) {
                if (ep.getFirstWatchedAt() == null) ep.setFirstWatchedAt(now);
                ep.setLastWatchedAt(now);
                ep.setWatchCount(ep.getWatchCount() + (wasWatched ? 0 : 1));
            }
            episodeProgressRepository.save(ep);
            accepted.add(new EpisodeProgressEntry(mediaType, tmdbId, effectiveSeasonNumber, episodeNumber, watched));
            if (!wasWatched && watched) {
                newlyWatched.add(episodeNumber);
            }
        }

        if (!newlyWatched.isEmpty()) {
            promoteShowToWatching(entry, now);
            promoteSeasonToWatching(entry.getId(), effectiveSeasonNumber);
        }
        entry.setLastInteractedAt(now);
        libraryEntryRepository.save(entry);

        String activitySummary = null;
        if (!newlyWatched.isEmpty()) {
            activitySummary = activityPostService.postEpisodesWatched(
                    userId, media, entry, effectiveSeasonNumber, newlyWatched);
        }
        boolean seasonCompleted = !newlyWatched.isEmpty()
                && maybeCompleteSeason(userId, media, entry, (int) tmdbId, effectiveSeasonNumber, seasonEpisodes);
        return new EpisodeProgressBatchResponse(
                mediaType,
                tmdbId,
                effectiveSeasonNumber,
                accepted,
                rejected,
                seasonCompleted,
                activitySummary
        );
    }

    @Transactional(readOnly = true)
    public SeasonEntryResponse getSeasonEntry(
            UUID userId, String mediaType, long tmdbId, int seasonNumber) {
        return getSeasonEntry(userId, mediaType, tmdbId, seasonNumber, MediaVariant.main.name());
    }

    @Transactional(readOnly = true)
    public SeasonEntryResponse getSeasonEntry(
            UUID userId, String mediaType, long tmdbId, int seasonNumber, String rawVariant) {
        MediaKind kind = parseMediaKind(mediaType);
        MediaVariant variant = parseMediaVariant(rawVariant);
        final int effectiveSeasonNumber = normalizeSeasonForVariant(variant, seasonNumber);
        requireTv(kind);
        Optional<LibraryEntryEntity> entry = findEntry(userId, kind, tmdbId, variant);
        if (entry.isEmpty()) {
            return emptySeasonResponse(mediaType, tmdbId, effectiveSeasonNumber);
        }
        Optional<SeasonProgressEntity> season = seasonProgressRepository
                .findByLibraryEntryIdAndSeasonNumber(entry.get().getId(), effectiveSeasonNumber);
        return season.map(s -> toSeasonResponse(mediaType, tmdbId, s))
                .orElseGet(() -> emptySeasonResponse(mediaType, tmdbId, effectiveSeasonNumber));
    }

    @Transactional
    public SeasonEntryResponse upsertSeasonEntry(
            UUID userId,
            String mediaType,
            long tmdbId,
            int seasonNumber,
            SeasonEntryRequest request
    ) {
        return upsertSeasonEntry(userId, mediaType, tmdbId, seasonNumber, request, MediaVariant.main.name());
    }

    @Transactional
    public SeasonEntryResponse upsertSeasonEntry(
            UUID userId,
            String mediaType,
            long tmdbId,
            int seasonNumber,
            SeasonEntryRequest request,
            String rawVariant
    ) {
        MediaKind kind = parseMediaKind(mediaType);
        MediaVariant variant = parseMediaVariant(rawVariant);
        final int effectiveSeasonNumber = normalizeSeasonForVariant(variant, seasonNumber);
        requireTv(kind);
        LibraryStatus newStatus = parseStatus(request.status());
        if (request.score() != null) {
            requireSeasonRateable((int) tmdbId, effectiveSeasonNumber, variant);
        }
        MediaEntity media = resolveOrCreate(kind, tmdbId, variant);
        OffsetDateTime now = OffsetDateTime.now();
        LibraryEntryEntity entry = libraryEntryRepository.findByUserIdAndMediaId(userId, media.getId())
                .orElseGet(() -> {
                    LibraryEntryEntity e = new LibraryEntryEntity(userId, media.getId(), LibraryStatus.watching);
                    e.setStartedAt(now);
                    e.setLastInteractedAt(now);
                    return libraryEntryRepository.save(e);
                });

        SeasonProgressEntity season = seasonProgressRepository
                .findByLibraryEntryIdAndSeasonNumber(entry.getId(), effectiveSeasonNumber)
                .orElseGet(() -> new SeasonProgressEntity(entry.getId(), effectiveSeasonNumber));

        LibraryStatus previousSeasonStatus = season.getStatus();
        LibraryStatus effectiveStatus = newStatus == null ? previousSeasonStatus : newStatus;
        boolean seasonStatusChanged = newStatus != null && newStatus != previousSeasonStatus;
        if (newStatus == LibraryStatus.completed && previousSeasonStatus != LibraryStatus.completed) {
            requireSeasonFullyAired((int) tmdbId, effectiveSeasonNumber);
        }
        if (newStatus != null) {
            season.setStatus(newStatus);
        }
        if (request.score() != null) {
            season.setScore(BigDecimal.valueOf(request.score()).setScale(1, RoundingMode.HALF_UP));
        }
        if (request.rewatches() != null) {
            season.setRewatches(Math.max(0, request.rewatches()));
        }
        OffsetDateTime parsedStarted = parseDateTime(request.startedAt());
        if (parsedStarted != null) {
            season.setStartedAtOverride(parsedStarted);
        }
        OffsetDateTime parsedCompleted = parseDateTime(request.completedAt());
        if (effectiveStatus == LibraryStatus.completed) {
            if (parsedCompleted != null) {
                season.setCompletedAtOverride(parsedCompleted);
            }
            clampSeasonStartedOverrideToCompleted(season);
        } else if (newStatus != null) {
            season.setCompletedAtOverride(null);
        }
        SeasonProgressEntity saved = seasonProgressRepository.save(season);
        cascadeShowStatusFromSeason(entry, newStatus, now);

        if (seasonStatusChanged) {
            activityPostService.postSeasonStatusChange(
                    userId, media, entry, effectiveSeasonNumber, previousSeasonStatus, newStatus);
        }

        if (newStatus == LibraryStatus.completed) {
            silentlyMarkSeasonEpisodesWatched(entry.getId(), mediaType, (int) tmdbId, effectiveSeasonNumber);
            saved = reapplySeasonDateOverrides(entry.getId(), effectiveSeasonNumber, season);
            maybeCompleteShow(userId, media, entry, (int) tmdbId);
        }

        entry.setLastInteractedAt(now);
        libraryEntryRepository.save(entry);

        return toSeasonResponse(mediaType, tmdbId, saved);
    }

    private void clampSeasonStartedOverrideToCompleted(SeasonProgressEntity season) {
        OffsetDateTime completedAt = effectiveSeasonCompletedAt(season);
        OffsetDateTime startedAt = effectiveSeasonStartedAt(season);
        if (completedAt != null && (startedAt == null || completedAt.isBefore(startedAt))) {
            season.setStartedAtOverride(completedAt);
        }
    }

    private SeasonProgressEntity reapplySeasonDateOverrides(
            UUID libraryEntryId,
            int seasonNumber,
            SeasonProgressEntity source
    ) {
        if (source.getStartedAtOverride() == null && source.getCompletedAtOverride() == null) {
            return source;
        }
        SeasonProgressEntity current = seasonProgressRepository
                .findByLibraryEntryIdAndSeasonNumber(libraryEntryId, seasonNumber)
                .orElse(source);
        current.setStartedAtOverride(source.getStartedAtOverride());
        current.setCompletedAtOverride(source.getCompletedAtOverride());
        return seasonProgressRepository.save(current);
    }

    private void cascadeShowStatusFromSeason(
            LibraryEntryEntity entry, LibraryStatus seasonStatus, OffsetDateTime now) {
        if (seasonStatus == null) return;
        if (seasonStatus == LibraryStatus.watching) {
            promoteShowToWatching(entry, now);
            return;
        }
        if (seasonStatus == LibraryStatus.paused || seasonStatus == LibraryStatus.dropped) {
            entry.setStatus(seasonStatus);
            if (entry.getStartedAt() == null) entry.setStartedAt(now);
            if (entry.getCompletedAt() != null) entry.setCompletedAt(null);
        }
    }

    /**
     * Silently flips the show back to "watching" whenever episode activity
     * means it is no longer just planned, paused, dropped, or completed.
     */
    private void promoteShowToWatching(LibraryEntryEntity entry, OffsetDateTime now) {
        if (entry.getStatus() == LibraryStatus.watching) return;
        entry.setStatus(LibraryStatus.watching);
        if (entry.getStartedAt() == null) entry.setStartedAt(now);
        if (entry.getCompletedAt() != null) entry.setCompletedAt(null);
    }

    /**
     * Silently flips the season's status to "watching" if it previously had
     * any non-watching status (or unset). Mirrors the show-level promotion
     * so the season-status select stops showing "+ Add this season…" once
     * the user starts checking off episodes.
     */
    private void promoteSeasonToWatching(UUID libraryEntryId, int seasonNumber) {
        if (entityManager != null) {
            entityManager.flush();
        }
        jdbcTemplate.update(
                """
                insert into public.season_progress (
                    id, library_entry_id, season_number,
                    status, is_completed, watched_episode_count,
                    created_at, updated_at
                )
                values (
                    ?, ?, ?,
                    'watching'::public.library_status, false, 0,
                    now(), now()
                )
                on conflict (library_entry_id, season_number)
                do update set
                    status = excluded.status,
                    is_completed = false,
                    updated_at = now()
                where public.season_progress.status is distinct from excluded.status
                   or public.season_progress.is_completed = true
                """,
                UUID.randomUUID(),
                libraryEntryId,
                seasonNumber
        );
    }

    /**
     * If every episode of the season has been watched (and every episode has
     * aired), promotes the season to completed, emits the season post, and
     * cascades into {@link #maybeCompleteShow}. Returns true when it fired,
     * which lets callers suppress the per-episode post for the final mark.
     */
    private boolean maybeCompleteSeason(
            UUID userId,
            MediaEntity media,
            LibraryEntryEntity entry,
            int tmdbId,
            int seasonNumber
    ) {
        return maybeCompleteSeason(
                userId,
                media,
                entry,
                tmdbId,
                seasonNumber,
                seasonEpisodesOrEmpty(tmdbId, seasonNumber)
        );
    }

    private boolean maybeCompleteSeason(
            UUID userId,
            MediaEntity media,
            LibraryEntryEntity entry,
            int tmdbId,
            int seasonNumber,
            List<SeasonEpisodeResponse> episodes
    ) {
        var spOpt = seasonProgressRepository.findByLibraryEntryIdAndSeasonNumber(
                entry.getId(), seasonNumber);
        if (spOpt.isEmpty()) return false;
        var season = spOpt.get();
        if (season.getStatus() == LibraryStatus.completed) return false;

        if (episodes.isEmpty()) return false;

        java.time.LocalDate today = java.time.LocalDate.now();
        for (var ep : episodes) {
            if (ep.airDate() == null || ep.airDate().isBlank()) return false;
            try {
                if (java.time.LocalDate.parse(ep.airDate()).isAfter(today)) return false;
            } catch (java.time.format.DateTimeParseException ex) {
                return false;
            }
        }

        long watched = episodeProgressRepository
                .countByLibraryEntryIdAndSeasonNumberAndWatchedTrue(entry.getId(), seasonNumber);
        if (watched < episodes.size()) return false;

        LibraryStatus previous = season.getStatus();
        season.setStatus(LibraryStatus.completed);
        season.setCompleted(true);
        season.setTotalEpisodeCount(episodes.size());
        seasonProgressRepository.save(season);

        activityPostService.postSeasonStatusChange(
                userId, media, entry, seasonNumber, previous, LibraryStatus.completed);
        maybeCompleteShow(userId, media, entry, tmdbId);
        return true;
    }

    private Map<Integer, Boolean> normalizedChanges(EpisodeProgressBatchRequest request) {
        Map<Integer, Boolean> changes = new LinkedHashMap<>();
        if (request == null) {
            return changes;
        }
        for (EpisodeProgressBatchRequest.Change change : request.changes()) {
            if (change == null) {
                continue;
            }
            changes.put(change.episodeNumber(), change.watched());
        }
        return changes;
    }

    private List<SeasonEpisodeResponse> seasonEpisodesOrEmpty(int tmdbId, int seasonNumber) {
        try {
            return catalogService.getSeasonEpisodes("tv", tmdbId, seasonNumber);
        } catch (RuntimeException ex) {
            return List.of();
        }
    }

    private boolean isKnownUnairedEpisode(List<SeasonEpisodeResponse> episodes, int episodeNumber) {
        return episodes.stream()
                .filter(episode -> episode.episodeNumber() == episodeNumber)
                .findFirst()
                .map(this::isUnairedEpisode)
                .orElse(false);
    }

    private boolean isUnairedEpisode(SeasonEpisodeResponse episode) {
        String airDate = episode.airDate();
        if (airDate == null || airDate.isBlank()) {
            return true;
        }
        try {
            return java.time.LocalDate.parse(airDate).isAfter(java.time.LocalDate.now());
        } catch (java.time.format.DateTimeParseException ex) {
            return false;
        }
    }

    /**
     * If every season of the show has been marked completed, promote the
     * show-level library entry to completed too and emit the show-level post.
     * Relies on the TMDB detail for the canonical season count.
     */
    private void maybeCompleteShow(
            UUID userId, MediaEntity media, LibraryEntryEntity entry, int tmdbId) {
        if (entry.getStatus() == LibraryStatus.completed) return;
        if (media.getMediaVariant() == MediaVariant.specials) {
            long completedSpecials = seasonProgressRepository
                    .countByLibraryEntryIdAndStatusAndSeasonNumberGreaterThan(
                            entry.getId(), LibraryStatus.completed, -1);
            if (completedSpecials <= 0) return;
            LibraryStatus previousShowStatus = entry.getStatus();
            entry.setStatus(LibraryStatus.completed);
            if (entry.getCompletedAt() == null) entry.setCompletedAt(OffsetDateTime.now());
            libraryEntryRepository.save(entry);
            activityPostService.postLibraryStatusChange(
                    userId, media, entry, previousShowStatus, LibraryStatus.completed);
            return;
        }
        int seasonCount;
        String tmdbStatus;
        try {
            var detail = catalogService.getMediaDetail("tv", tmdbId);
            seasonCount = detail.seasonCount();
            tmdbStatus = detail.status();
        } catch (RuntimeException ex) {
            return;
        }
        if (seasonCount <= 0) return;
        // Only auto-promote when the show itself is finished on TMDB. Shows
        // like "Returning Series" keep adding seasons, so completing every
        // currently-aired season does not mean the show is done.
        if (!isTvEnded(tmdbStatus)) return;
        long completed = seasonProgressRepository
                .countByLibraryEntryIdAndStatusAndSeasonNumberGreaterThan(
                        entry.getId(), LibraryStatus.completed, 0);
        if (completed < seasonCount) return;

        LibraryStatus previousShowStatus = entry.getStatus();
        entry.setStatus(LibraryStatus.completed);
        if (entry.getCompletedAt() == null) entry.setCompletedAt(OffsetDateTime.now());
        libraryEntryRepository.save(entry);
        activityPostService.postLibraryStatusChange(
                userId, media, entry, previousShowStatus, LibraryStatus.completed);
    }

    private Optional<RewatchPassEntity> findActiveSeasonRewatch(UUID libraryEntryId, int seasonNumber) {
        if (rewatchPassRepository == null) return Optional.empty();
        return rewatchPassRepository.findFirstByLibraryEntryIdAndScopeAndSeasonNumberAndStatus(
                libraryEntryId,
                RewatchScope.season,
                seasonNumber,
                RewatchStatus.active
        );
    }

    private void requireCompletedSeason(UUID libraryEntryId, int seasonNumber) {
        SeasonProgressEntity season = seasonProgressRepository
                .findByLibraryEntryIdAndSeasonNumber(libraryEntryId, seasonNumber)
                .orElseThrow(() -> new ResponseStatusException(
                        HttpStatus.BAD_REQUEST,
                        "Complete this season before starting a rewatch"
                ));
        if (!isSeasonCompleteForRewatch(season)) {
            throw new ResponseStatusException(
                    HttpStatus.BAD_REQUEST,
                    "Complete this season before starting a rewatch"
            );
        }
    }

    private boolean isSeasonCompleteForRewatch(SeasonProgressEntity season) {
        if (season == null) return false;
        if (season.isCompleted() || season.getStatus() == LibraryStatus.completed) return true;
        Integer total = season.getTotalEpisodeCount();
        return total != null && total > 0 && season.getWatchedEpisodeCount() >= total;
    }

    private boolean maybeCompleteSeasonRewatch(
            UUID userId,
            MediaEntity media,
            LibraryEntryEntity entry,
            RewatchPassEntity pass,
            int tmdbId,
            int seasonNumber
    ) {
        if (pass.getStatus() == RewatchStatus.completed) return false;
        List<com.quacktrack.dto.response.SeasonEpisodeResponse> episodes;
        try {
            episodes = catalogService.getSeasonEpisodes("tv", tmdbId, seasonNumber);
        } catch (RuntimeException ex) {
            return false;
        }
        java.time.LocalDate today = java.time.LocalDate.now();
        List<com.quacktrack.dto.response.SeasonEpisodeResponse> airedEpisodes = episodes.stream()
                .filter(ep -> ep.airDate() != null && !ep.airDate().isBlank())
                .filter(ep -> {
                    try {
                        return !java.time.LocalDate.parse(ep.airDate()).isAfter(today);
                    } catch (java.time.format.DateTimeParseException ex) {
                        return false;
                    }
                })
                .toList();
        if (airedEpisodes.isEmpty()) return false;

        Set<Integer> watched = rewatchEpisodeProgressRepository
                .findByRewatchPassIdAndSeasonNumber(pass.getId(), seasonNumber)
                .stream()
                .filter(RewatchEpisodeProgressEntity::isWatched)
                .map(RewatchEpisodeProgressEntity::getEpisodeNumber)
                .collect(Collectors.toSet());
        boolean complete = airedEpisodes.stream().allMatch(ep -> watched.contains(ep.episodeNumber()));
        if (!complete) return false;

        pass.complete(OffsetDateTime.now());
        rewatchPassRepository.save(pass);
        activityPostService.postSeasonRewatched(userId, media, entry, seasonNumber);
        int seasonRewatches = seasonRewatchCount(entry.getId(), seasonNumber);
        int showRewatches = showRewatchCount(entry.getId(), tmdbId);
        if (showRewatches >= seasonRewatches && seasonRewatches > 0) {
            activityPostService.postShowRewatched(userId, media, entry);
        }
        return true;
    }

    private RewatchProgressResponse toRewatchProgressResponse(
            String mediaType,
            long tmdbId,
            LibraryEntryEntity entry,
            RewatchPassEntity pass
    ) {
        int seasonNumber = pass.getSeasonNumber() == null ? 0 : pass.getSeasonNumber();
        List<EpisodeProgressItem> episodes = rewatchEpisodeProgressRepository == null || pass.getId() == null
                ? List.of()
                : rewatchEpisodeProgressRepository
                        .findByRewatchPassIdAndSeasonNumber(pass.getId(), seasonNumber)
                        .stream()
                        .map(ep -> new EpisodeProgressItem(ep.getEpisodeNumber(), ep.isWatched()))
                        .toList();
        return new RewatchProgressResponse(
                mediaType,
                tmdbId,
                seasonNumber,
                pass.getStatus().name(),
                pass.getStartedAt() == null ? null : pass.getStartedAt().toString(),
                pass.getCompletedAt() == null ? null : pass.getCompletedAt().toString(),
                seasonRewatchCount(entry.getId(), seasonNumber),
                showRewatchCount(entry.getId(), (int) tmdbId),
                episodes
        );
    }

    private RewatchProgressResponse emptyRewatchProgress(String mediaType, long tmdbId, int seasonNumber) {
        return new RewatchProgressResponse(mediaType, tmdbId, seasonNumber, null, null, null, 0, 0, List.of());
    }

    private RewatchProgressResponse emptyRewatchProgressWithCounts(
            String mediaType, long tmdbId, int seasonNumber, LibraryEntryEntity entry) {
        return new RewatchProgressResponse(
                mediaType,
                tmdbId,
                seasonNumber,
                null,
                null,
                null,
                seasonRewatchCount(entry.getId(), seasonNumber),
                showRewatchCount(entry.getId(), (int) tmdbId),
                List.of()
        );
    }

    private int movieRewatchCount(UUID libraryEntryId) {
        if (rewatchPassRepository == null || libraryEntryId == null) return 0;
        return Math.toIntExact(rewatchPassRepository.countByLibraryEntryIdAndScopeAndStatus(
                libraryEntryId, RewatchScope.movie, RewatchStatus.completed));
    }

    private int seasonRewatchCount(UUID libraryEntryId, int seasonNumber) {
        if (rewatchPassRepository == null || libraryEntryId == null) return 0;
        return Math.toIntExact(rewatchPassRepository.countByLibraryEntryIdAndScopeAndSeasonNumberAndStatus(
                libraryEntryId, RewatchScope.season, seasonNumber, RewatchStatus.completed));
    }

    private int showRewatchCount(UUID libraryEntryId, int tmdbId) {
        if (rewatchPassRepository == null || libraryEntryId == null) return 0;
        com.quacktrack.dto.response.MediaDetailResponse detail;
        try {
            detail = catalogService.getMediaDetail("tv", tmdbId);
        } catch (RuntimeException ex) {
            return 0;
        }
        if (detail == null) return 0;
        List<com.quacktrack.dto.response.MediaSeasonResponse> normalSeasons = detail.seasons().stream()
                .filter(season -> season.seasonNumber() != null && season.seasonNumber() > 0)
                .toList();
        if (normalSeasons.isEmpty()) return 0;
        Map<Integer, Integer> counts = rewatchPassRepository
                .countCompletedSeasonRewatchesByLibraryEntryId(libraryEntryId)
                .stream()
                .collect(Collectors.toMap(
                        row -> ((Number) row[0]).intValue(),
                        row -> ((Number) row[1]).intValue(),
                        Math::max
                ));
        int min = Integer.MAX_VALUE;
        for (var season : normalSeasons) {
            int seasonNumber = season.seasonNumber();
            min = Math.min(min, counts.getOrDefault(seasonNumber, 0));
        }
        return min == Integer.MAX_VALUE ? 0 : min;
    }

    private int rewatchCountForMedia(LibraryEntryEntity entry, MediaEntity media) {
        if (entry == null || media == null) return 0;
        if (media.getMediaType() == MediaKind.movie) {
            return movieRewatchCount(entry.getId());
        }
        if (media.getMediaVariant() == MediaVariant.specials) {
            return seasonRewatchCount(entry.getId(), 0);
        }
        return showRewatchCount(entry.getId(), (int) media.getTmdbId());
    }

    private LibraryItemDetailResponse.ActiveRewatchSummary activeRewatchSummary(
            UUID libraryEntryId,
            int tmdbId,
            List<SeasonProgressEntity> seasons
    ) {
        if (rewatchPassRepository == null || rewatchEpisodeProgressRepository == null || libraryEntryId == null) {
            return null;
        }
        Optional<RewatchPassEntity> active = rewatchPassRepository
                .findFirstByLibraryEntryIdAndScopeAndStatusOrderByStartedAtDesc(
                        libraryEntryId, RewatchScope.season, RewatchStatus.active);
        if (active.isEmpty() || active.get().getSeasonNumber() == null) return null;
        RewatchPassEntity pass = active.get();
        int seasonNumber = pass.getSeasonNumber();
        Integer total = seasons.stream()
                .filter(s -> s.getSeasonNumber() == seasonNumber)
                .map(SeasonProgressEntity::getTotalEpisodeCount)
                .filter(t -> t != null && t > 0)
                .findFirst()
                .orElse(null);
        Set<Integer> watched = rewatchEpisodeProgressRepository
                .findByRewatchPassIdAndSeasonNumber(pass.getId(), seasonNumber)
                .stream()
                .filter(RewatchEpisodeProgressEntity::isWatched)
                .map(RewatchEpisodeProgressEntity::getEpisodeNumber)
                .collect(Collectors.toCollection(HashSet::new));
        List<Integer> catalogEpisodes = airedEpisodeNumbersForSeason(tmdbId, seasonNumber);
        if (!catalogEpisodes.isEmpty()) {
            total = catalogEpisodes.size();
        }
        Integer next = null;
        for (Integer episodeNumber : catalogEpisodes) {
            if (!watched.contains(episodeNumber)) {
                next = episodeNumber;
                break;
            }
        }
        if (next == null && catalogEpisodes.isEmpty() && total != null) {
            for (int i = 1; i <= total; i++) {
                if (!watched.contains(i)) {
                    next = i;
                    break;
                }
            }
        }
        return new LibraryItemDetailResponse.ActiveRewatchSummary(
                seasonNumber,
                next,
                watched.size(),
                total,
                pass.getStartedAt() == null ? null : pass.getStartedAt().toString()
        );
    }

    private List<Integer> airedEpisodeNumbersForSeason(int tmdbId, int seasonNumber) {
        List<com.quacktrack.dto.response.SeasonEpisodeResponse> episodes;
        try {
            episodes = catalogService.getSeasonEpisodes("tv", tmdbId, seasonNumber);
        } catch (RuntimeException ex) {
            return List.of();
        }
        java.time.LocalDate today = java.time.LocalDate.now();
        return episodes.stream()
                .filter(ep -> ep.episodeNumber() != null && ep.episodeNumber() > 0)
                .filter(ep -> {
                    String airDate = ep.airDate();
                    if (airDate == null || airDate.isBlank()) return false;
                    try {
                        return !java.time.LocalDate.parse(airDate).isAfter(today);
                    } catch (DateTimeParseException ex) {
                        return true;
                    }
                })
                .map(com.quacktrack.dto.response.SeasonEpisodeResponse::episodeNumber)
                .distinct()
                .sorted()
                .toList();
    }

    private void requireFullyReleased(MediaKind kind, int tmdbId) {
        String status;
        try {
            status = catalogService.getMediaDetail(kind.name(), tmdbId).status();
        } catch (RuntimeException ex) {
            // TMDB hiccup — don't block the user. The frontend already does
            // its own disabling, so reaching this point with bad data is rare.
            return;
        }
        if (kind == MediaKind.tv) {
            if (!isTvEnded(status)) {
                throw new ResponseStatusException(
                        HttpStatus.BAD_REQUEST,
                        "Cannot mark a show as completed until it has finished airing"
                );
            }
        } else {
            if (!isMovieReleased(status)) {
                throw new ResponseStatusException(
                        HttpStatus.BAD_REQUEST,
                        "Cannot mark a movie as completed before it has been released"
                );
            }
        }
    }

    private void requireEpisodeAired(int tmdbId, int seasonNumber, int episodeNumber) {
        List<com.quacktrack.dto.response.SeasonEpisodeResponse> episodes;
        try {
            episodes = catalogService.getSeasonEpisodes("tv", tmdbId, seasonNumber);
        } catch (RuntimeException ex) {
            return;
        }
        var match = episodes.stream()
                .filter(e -> e.episodeNumber() == episodeNumber)
                .findFirst();
        if (match.isEmpty()) return;
        String airDate = match.get().airDate();
        if (airDate == null || airDate.isBlank()) {
            throw new ResponseStatusException(
                    HttpStatus.BAD_REQUEST,
                    "This episode has no air date yet"
            );
        }
        try {
            if (java.time.LocalDate.parse(airDate).isAfter(java.time.LocalDate.now())) {
                throw new ResponseStatusException(
                        HttpStatus.BAD_REQUEST,
                        "This episode has not aired yet"
                );
            }
        } catch (java.time.format.DateTimeParseException ex) {
            // Malformed TMDB date — allow through.
        }
    }

    private void requireSeasonFullyAired(int tmdbId, int seasonNumber) {
        List<com.quacktrack.dto.response.SeasonEpisodeResponse> episodes;
        try {
            episodes = catalogService.getSeasonEpisodes("tv", tmdbId, seasonNumber);
        } catch (RuntimeException ex) {
            return;
        }
        if (episodes.isEmpty()) return;
        java.time.LocalDate today = java.time.LocalDate.now();
        for (var ep : episodes) {
            String airDate = ep.airDate();
            if (airDate == null || airDate.isBlank()) {
                throw new ResponseStatusException(
                        HttpStatus.BAD_REQUEST,
                        "Cannot complete this season — some episodes have no air date yet"
                );
            }
            java.time.LocalDate aired;
            try {
                aired = java.time.LocalDate.parse(airDate);
            } catch (java.time.format.DateTimeParseException ex) {
                continue;
            }
            if (aired.isAfter(today)) {
                throw new ResponseStatusException(
                        HttpStatus.BAD_REQUEST,
                        "Cannot complete this season until all episodes have aired"
                );
            }
        }
    }

    private static boolean isTvEnded(String status) {
        return status != null && ("Ended".equalsIgnoreCase(status) || "Canceled".equalsIgnoreCase(status));
    }

    private static boolean isMovieReleased(String status) {
        return status != null && "Released".equalsIgnoreCase(status);
    }

    private void requireMediaRateable(MediaKind kind, int tmdbId, MediaVariant variant) {
        if (kind == MediaKind.movie) {
            requireReleasedDate(
                    catalogService.getMediaDetail(kind.name(), tmdbId).releaseDate(),
                    "Cannot rate this movie before it has been released"
            );
            return;
        }
        if (variant == MediaVariant.specials) {
            requireSeasonRateable(tmdbId, 0, variant, "Cannot rate these specials before they have premiered");
            return;
        }
        requireReleasedDate(
                catalogService.getMediaDetail(kind.name(), tmdbId).releaseDate(),
                "Cannot rate this show before it has premiered"
        );
    }

    private void requireSeasonRateable(int tmdbId, int seasonNumber, MediaVariant variant) {
        requireSeasonRateable(tmdbId, seasonNumber, variant, "Cannot rate this season before it has premiered");
    }

    private void requireSeasonRateable(int tmdbId, int seasonNumber, MediaVariant variant, String message) {
        var detail = variant == MediaVariant.specials
                ? catalogService.getSpecialsDetail(tmdbId)
                : catalogService.getMediaDetail(MediaKind.tv.name(), tmdbId);
        Optional<MediaSeasonResponse> season = detail.seasons() == null
                ? Optional.empty()
                : detail.seasons()
                        .stream()
                        .filter(candidate -> candidate.seasonNumber() != null && candidate.seasonNumber() == seasonNumber)
                        .findFirst();
        if (season.isPresent() && hasCatalogDate(season.get().airDate())) {
            requireReleasedDate(season.get().airDate(), message);
            return;
        }

        boolean airedEpisodeExists = catalogService.getSeasonEpisodes(MediaKind.tv.name(), tmdbId, seasonNumber)
                .stream()
                .map(SeasonEpisodeResponse::airDate)
                .anyMatch(this::isReleasedDate);
        if (!airedEpisodeExists) {
            throw new ResponseStatusException(HttpStatus.BAD_REQUEST, message);
        }
    }

    private void requireReleasedDate(String rawDate, String message) {
        if (!isReleasedDate(rawDate)) {
            throw new ResponseStatusException(HttpStatus.BAD_REQUEST, message);
        }
    }

    private boolean isReleasedDate(String rawDate) {
        LocalDate date = parseCatalogDate(rawDate);
        return date != null && !date.isAfter(LocalDate.now());
    }

    private boolean hasCatalogDate(String rawDate) {
        return rawDate != null && !rawDate.isBlank() && parseCatalogDate(rawDate) != null;
    }

    private LocalDate parseCatalogDate(String rawDate) {
        if (rawDate == null || rawDate.isBlank()) {
            return null;
        }
        try {
            return LocalDate.parse(rawDate);
        } catch (DateTimeParseException exception) {
            return null;
        }
    }

    /**
     * Marks every episode in the given season as watched without firing a
     * per-episode post. Used when the user marks the whole season as
     * completed — the season-level post is enough.
     */
    private void silentlyMarkSeasonEpisodesWatched(
            UUID libraryEntryId, String mediaType, int tmdbId, int seasonNumber) {
        List<com.quacktrack.dto.response.SeasonEpisodeResponse> episodes;
        try {
            episodes = catalogService.getSeasonEpisodes(mediaType, tmdbId, seasonNumber);
        } catch (RuntimeException ex) {
            return; // TMDB miss — don't block the status change
        }
        OffsetDateTime now = OffsetDateTime.now();
        for (var ep : episodes) {
            var row = episodeProgressRepository
                    .findByLibraryEntryIdAndSeasonNumberAndEpisodeNumber(
                            libraryEntryId, seasonNumber, ep.episodeNumber())
                    .orElseGet(() -> new EpisodeProgressEntity(
                            libraryEntryId, seasonNumber, ep.episodeNumber()));
            if (row.isWatched()) continue;
            row.setWatched(true);
            if (row.getFirstWatchedAt() == null) row.setFirstWatchedAt(now);
            row.setLastWatchedAt(now);
            row.setWatchCount(row.getWatchCount() + 1);
            episodeProgressRepository.save(row);
        }
    }

    private void silentlyCompleteSpecials(LibraryEntryEntity entry, int tmdbId) {
        silentlyMarkSeasonEpisodesWatched(entry.getId(), "tv", tmdbId, 0);
        seasonProgressRepository.findByLibraryEntryIdAndSeasonNumber(entry.getId(), 0)
                .ifPresentOrElse(season -> {
                    season.setStatus(LibraryStatus.completed);
                    season.setCompleted(true);
                    seasonProgressRepository.save(season);
                }, () -> {
                    SeasonProgressEntity season = new SeasonProgressEntity(entry.getId(), 0);
                    season.setStatus(LibraryStatus.completed);
                    season.setCompleted(true);
                    seasonProgressRepository.save(season);
                });
    }

    /**
     * Finds the next unwatched, already-aired episode across the show's
     * seasons and marks it as watched. Returns the episode that was
     * marked, or empty if nothing is left to watch.
     */
    @Transactional
    public java.util.Optional<com.quacktrack.dto.response.EpisodeProgressEntry> markNextEpisode(
            UUID userId, String mediaType, long tmdbId) {
        return markNextEpisode(userId, mediaType, tmdbId, MediaVariant.main.name());
    }

    @Transactional
    public java.util.Optional<com.quacktrack.dto.response.EpisodeProgressEntry> markNextEpisode(
            UUID userId, String mediaType, long tmdbId, String rawVariant) {
        MediaKind kind = parseMediaKind(mediaType);
        MediaVariant variant = parseMediaVariant(rawVariant);
        requireTv(kind);
        MediaEntity media = resolveOrCreate(kind, tmdbId, variant);
        LibraryEntryEntity entry = libraryEntryRepository.findByUserIdAndMediaId(userId, media.getId())
                .orElseGet(() -> {
                    LibraryEntryEntity e = new LibraryEntryEntity(
                            userId, media.getId(), LibraryStatus.watching);
                    e.setStartedAt(OffsetDateTime.now());
                    e.setLastInteractedAt(OffsetDateTime.now());
                    LibraryEntryEntity saved = libraryEntryRepository.save(e);
                    activityPostService.postLibraryStatusChange(
                            userId, media, saved, null, LibraryStatus.watching);
                    return saved;
                });

        var candidate = findNextAiredEpisode(entry.getId(), (int) tmdbId, variant);
        if (candidate == null) return java.util.Optional.empty();

        // Mark-next is also episode activity, so it should promote any
        // non-watching show the same way direct episode checks do.
        promoteShowToWatching(entry, OffsetDateTime.now());

        int seasonNumber = candidate.seasonNumber;
        int episodeNumber = candidate.episodeNumber;
        promoteSeasonToWatching(entry.getId(), seasonNumber);
        EpisodeProgressEntity row = episodeProgressRepository
                .findByLibraryEntryIdAndSeasonNumberAndEpisodeNumber(
                        entry.getId(), seasonNumber, episodeNumber)
                .orElseGet(() -> new EpisodeProgressEntity(entry.getId(), seasonNumber, episodeNumber));
        OffsetDateTime now = OffsetDateTime.now();
        row.setWatched(true);
        if (row.getFirstWatchedAt() == null) row.setFirstWatchedAt(now);
        row.setLastWatchedAt(now);
        row.setWatchCount(row.getWatchCount() + 1);
        episodeProgressRepository.save(row);
        entry.setLastInteractedAt(now);
        libraryEntryRepository.save(entry);
        boolean seasonJustCompleted = maybeCompleteSeason(
                userId, media, entry, (int) tmdbId, seasonNumber);
        if (!seasonJustCompleted) {
            activityPostService.postEpisodeWatched(userId, media, entry, seasonNumber, episodeNumber);
        }
        return java.util.Optional.of(new com.quacktrack.dto.response.EpisodeProgressEntry(
                mediaType, tmdbId, seasonNumber, episodeNumber, true));
    }

    /**
     * Returns progress info used by the UI to decide whether to enable the
     * advance-progress button (per-episode for TV, mark-completed for movies)
     * and what position to display.
     */
    @Transactional(readOnly = true)
    public com.quacktrack.dto.response.NextEpisodeInfoResponse peekNextEpisode(
            UUID userId, String mediaType, long tmdbId) {
        return peekNextEpisode(userId, mediaType, tmdbId, MediaVariant.main.name());
    }

    @Transactional(readOnly = true)
    public com.quacktrack.dto.response.NextEpisodeInfoResponse peekNextEpisode(
            UUID userId, String mediaType, long tmdbId, String rawVariant) {
        MediaKind kind = parseMediaKind(mediaType);
        MediaVariant variant = parseMediaVariant(rawVariant);
        var media = findMedia(kind, tmdbId, variant);
        if (media.isEmpty()) {
            return new com.quacktrack.dto.response.NextEpisodeInfoResponse(false, null);
        }
        var entry = libraryEntryRepository.findByUserIdAndMediaId(userId, media.get().getId());
        if (entry.isEmpty()) {
            return new com.quacktrack.dto.response.NextEpisodeInfoResponse(false, null);
        }

        if (kind == MediaKind.movie) {
            if (entry.get().getStatus() == LibraryStatus.completed) {
                return new com.quacktrack.dto.response.NextEpisodeInfoResponse(false, null);
            }
            boolean released;
            try {
                released = isMovieReleased(catalogService.getMediaDetail("movie", (int) tmdbId).status());
            } catch (RuntimeException ex) {
                released = false;
            }
            return new com.quacktrack.dto.response.NextEpisodeInfoResponse(released, null);
        }

        UUID entryId = entry.get().getId();
        var next = findNextAiredEpisode(entryId, (int) tmdbId, variant);
        var last = findLastWatchedEpisode(entryId);
        return new com.quacktrack.dto.response.NextEpisodeInfoResponse(next != null, last);
    }

    private com.quacktrack.dto.response.NextEpisodeInfoResponse.EpisodePosition
            findLastWatchedEpisode(UUID libraryEntryId) {
        return episodeProgressRepository
                .findFirstByLibraryEntryIdAndWatchedTrueOrderBySeasonNumberDescEpisodeNumberDesc(libraryEntryId)
                .map(ep -> new com.quacktrack.dto.response.NextEpisodeInfoResponse.EpisodePosition(
                        ep.getSeasonNumber(), ep.getEpisodeNumber()))
                .orElse(null);
    }

    private record NextEpisode(int seasonNumber, int episodeNumber) {
    }

    /**
     * Returns upcoming episodes for every TV show the user is currently
     * watching, sorted by soonest air date first. Uses TMDB's
     * {@code next_episode_to_air} field so we only need one TMDB call
     * per show rather than walking season detail endpoints.
     */
    @Transactional(readOnly = true)
    public List<com.quacktrack.dto.response.AiringSoonResponse> airingSoon(UUID userId) {
        List<LibraryEntryEntity> watching = libraryEntryRepository
                .findByUserIdAndStatus(userId, LibraryStatus.watching);
        if (watching.isEmpty()) return List.of();

        List<UUID> mediaIds = watching.stream().map(LibraryEntryEntity::getMediaId).toList();
        Map<UUID, MediaEntity> mediaById = mediaRepository.findAllById(mediaIds).stream()
                .collect(Collectors.toMap(MediaEntity::getId, m -> m, (a, b) -> a, HashMap::new));

        OffsetDateTime now = OffsetDateTime.now();
        List<com.quacktrack.dto.response.AiringSoonResponse> out = new java.util.ArrayList<>();
        for (LibraryEntryEntity entry : watching) {
            MediaEntity media = mediaById.get(entry.getMediaId());
            if (media == null || media.getMediaType() != MediaKind.tv) continue;
            tools.jackson.databind.JsonNode detail;
            try {
                detail = tmdbGateway.getMediaDetail("tv", (int) media.getTmdbId());
            } catch (RuntimeException ex) {
                continue;
            }

            // Start from TMDB's current next_episode_to_air when present, then
            // walk forward until we hit the first episode whose date is after
            // today, or whose exact timestamp is still in the future. That
            // lets date-only same-day episodes fall through while preserving
            // TMDB's already-advanced pointer once it moves forward.
            tools.jackson.databind.JsonNode next = detail.path("next_episode_to_air");
            int startSeason;
            int startEpisode;
            if (!next.isMissingNode() && !next.isNull()) {
                startSeason = next.path("season_number").asInt();
                startEpisode = next.path("episode_number").asInt();
            } else {
                startSeason = lastSeasonNumber(detail);
                startEpisode = 1;
            }
            if (startSeason <= 0) {
                continue;
            }

            NextAiring future = findUpcomingEpisode(
                    detail, (int) media.getTmdbId(), startSeason, startEpisode, now);
            if (future == null) continue;
            int seasonNumber = future.season;
            int episodeNumber = future.episode;
            String airDate = future.airDate;

            out.add(new com.quacktrack.dto.response.AiringSoonResponse(
                    "tv",
                    media.getTmdbId(),
                    media.getTitle(),
                    media.getPosterPath(),
                    seasonNumber,
                    episodeNumber,
                    airDate
            ));
        }
        out.sort(Comparator.comparing(
                response -> sortKey(response.airDate()),
                Comparator.nullsLast(Comparator.naturalOrder())
        ));
        return out;
    }

    private record NextAiring(int season, int episode, String airDate) {
    }

    /**
     * Walks the show's episodes from {@code (startSeason, startEpisode)}
     * onward to find the first one that hasn't yet aired. Includes episodes
     * that TMDB has announced but without a confirmed air_date (treated as
     * TBD). Used so "Airing Soon" surfaces the actual next episode even if
     * the user hasn't watched the previous one.
     */
    private NextAiring findUpcomingEpisode(
            tools.jackson.databind.JsonNode detail,
            int tmdbId,
            int startSeason,
            int startEpisode,
            OffsetDateTime now
    ) {
        for (tools.jackson.databind.JsonNode season : detail.path("seasons")) {
            int seasonNumber = season.path("season_number").asInt();
            if (seasonNumber < startSeason) continue;
            List<com.quacktrack.dto.response.SeasonEpisodeResponse> episodes;
            try {
                episodes = catalogService.getSeasonEpisodes("tv", tmdbId, seasonNumber);
            } catch (RuntimeException ex) {
                continue;
            }
            for (var ep : episodes) {
                if (seasonNumber == startSeason && ep.episodeNumber() < startEpisode) continue;
                String epAirDate = ep.airDate();
                if (epAirDate == null || epAirDate.isBlank()) {
                    // TBD on TMDB — announced but no date yet. Still counts
                    // as "not aired" so surface it.
                    return new NextAiring(seasonNumber, ep.episodeNumber(), null);
                }
                AiringTimestamp aired = parseAiringTimestamp(epAirDate);
                if (aired != null && aired.isAfter(now)) {
                    return new NextAiring(seasonNumber, ep.episodeNumber(), epAirDate);
                }
            }
        }
        return null;
    }

    private static int lastSeasonNumber(tools.jackson.databind.JsonNode detail) {
        int lastSeason = 0;
        for (tools.jackson.databind.JsonNode season : detail.path("seasons")) {
            int seasonNumber = season.path("season_number").asInt();
            if (seasonNumber > lastSeason) {
                lastSeason = seasonNumber;
            }
        }
        return lastSeason;
    }

    private record AiringTimestamp(java.time.LocalDate date, OffsetDateTime dateTime) {
        private boolean isAfter(OffsetDateTime now) {
            if (dateTime != null) {
                return dateTime.toInstant().isAfter(now.toInstant());
            }
            return date != null && date.isAfter(now.toLocalDate());
        }
    }

    private static AiringTimestamp parseAiringTimestamp(String iso) {
        if (iso == null || iso.isBlank()) {
            return null;
        }
        try {
            return new AiringTimestamp(null, OffsetDateTime.parse(iso));
        } catch (DateTimeParseException ignored) {
        }
        try {
            return new AiringTimestamp(java.time.LocalDate.parse(iso), null);
        } catch (java.time.format.DateTimeParseException ex) {
            return null;
        }
    }

    private static java.time.Instant sortKey(String iso) {
        AiringTimestamp timestamp = parseAiringTimestamp(iso);
        if (timestamp == null) {
            return null;
        }
        if (timestamp.dateTime() != null) {
            return timestamp.dateTime().toInstant();
        }
        return timestamp.date().atStartOfDay(java.time.ZoneId.systemDefault()).toInstant();
    }

    private static String textField(tools.jackson.databind.JsonNode node, String field) {
        tools.jackson.databind.JsonNode value = node.path(field);
        return value.isMissingNode() || value.isNull() ? null : value.asText();
    }

    private NextEpisode findNextAiredEpisode(UUID libraryEntryId, int tmdbId) {
        return findNextAiredEpisode(libraryEntryId, tmdbId, MediaVariant.main);
    }

    private NextEpisode findNextAiredEpisode(UUID libraryEntryId, int tmdbId, MediaVariant variant) {
        if (variant == MediaVariant.specials) {
            return findNextAiredEpisodeInSeason(libraryEntryId, tmdbId, 0);
        }
        com.quacktrack.dto.response.MediaDetailResponse detail;
        try {
            detail = catalogService.getMediaDetail("tv", tmdbId);
        } catch (RuntimeException ex) {
            return null;
        }
        if (detail == null || detail.seasons() == null) {
            return null;
        }
        java.time.LocalDate today = java.time.LocalDate.now();
        for (var season : detail.seasons()) {
            int seasonNumber = season.seasonNumber();
            if (seasonNumber <= 0) continue;
            NextEpisode next = findNextAiredEpisodeInSeason(libraryEntryId, tmdbId, seasonNumber, today);
            if (next != null) {
                return next;
            }
        }
        return null;
    }

    private NextEpisode findNextAiredEpisodeInSeason(UUID libraryEntryId, int tmdbId, int seasonNumber) {
        return findNextAiredEpisodeInSeason(libraryEntryId, tmdbId, seasonNumber, java.time.LocalDate.now());
    }

    private NextEpisode findNextAiredEpisodeInSeason(
            UUID libraryEntryId,
            int tmdbId,
            int seasonNumber,
            java.time.LocalDate today
    ) {
        var watchedNumbers = episodeProgressRepository
                .findByLibraryEntryIdAndSeasonNumber(libraryEntryId, seasonNumber)
                .stream()
                .filter(EpisodeProgressEntity::isWatched)
                .map(EpisodeProgressEntity::getEpisodeNumber)
                .collect(java.util.stream.Collectors.toSet());
        List<com.quacktrack.dto.response.SeasonEpisodeResponse> episodes;
        try {
            episodes = catalogService.getSeasonEpisodes("tv", tmdbId, seasonNumber);
        } catch (RuntimeException ex) {
            return null;
        }
        for (var ep : episodes) {
            if (watchedNumbers.contains(ep.episodeNumber())) continue;
            if (ep.airDate() == null || ep.airDate().isBlank()) continue;
            java.time.LocalDate air;
            try {
                air = java.time.LocalDate.parse(ep.airDate());
            } catch (java.time.format.DateTimeParseException ex) {
                continue;
            }
            if (air.isAfter(today)) continue;
            return new NextEpisode(seasonNumber, ep.episodeNumber());
        }
        return null;
    }

    private static boolean isNormalSeason(MediaSeasonResponse season) {
        return season != null && season.seasonNumber() != null && season.seasonNumber() > 0;
    }

    @Transactional(readOnly = true)
    public List<LibraryItemDetailResponse> listForUser(
            UUID userId, MediaKind mediaKindFilter, LibraryStatus statusFilter) {
        List<LibraryEntryEntity> entries = statusFilter == null
                ? libraryEntryRepository.findByUserId(userId)
                : libraryEntryRepository.findByUserIdAndStatus(userId, statusFilter);
        return toDetailResponses(entries, mediaKindFilter, true);
    }

    @Transactional(readOnly = true)
    public LibraryStatusCountsResponse countsForUser(UUID userId, MediaKind mediaKind) {
        if (mediaKind == null) {
            throw new ResponseStatusException(HttpStatus.BAD_REQUEST, "mediaType is required");
        }
        List<Object[]> rows = jdbcTemplate.query(
                """
                select le.status::text as status, count(*) as count
                from public.library_entries le
                join public.media m on m.id = le.media_id
                where le.user_id = ?
                  and m.media_type = ?::public.media_type
                group by le.status
                """,
                (rs, rowNum) -> new Object[] { rs.getString("status"), rs.getLong("count") },
                userId,
                mediaKind.name()
        );
        Map<LibraryStatus, Long> counts = new java.util.EnumMap<>(LibraryStatus.class);
        for (Object[] row : rows) {
            LibraryStatus status = LibraryStatus.fromString((String) row[0]);
            counts.put(status, ((Number) row[1]).longValue());
        }
        long watching = counts.getOrDefault(LibraryStatus.watching, 0L);
        long completed = counts.getOrDefault(LibraryStatus.completed, 0L);
        long planning = counts.getOrDefault(LibraryStatus.planning, 0L);
        long paused = counts.getOrDefault(LibraryStatus.paused, 0L);
        long dropped = counts.getOrDefault(LibraryStatus.dropped, 0L);
        return new LibraryStatusCountsResponse(
                watching + completed + planning + paused + dropped,
                watching,
                completed,
                planning,
                paused,
                dropped
        );
    }

    @Transactional(readOnly = true)
    public PagedResponse<LibraryItemDetailResponse> pageForUser(
            UUID userId,
            MediaKind mediaKind,
            LibraryStatus status,
            String sort,
            String direction,
            int page,
            int size
    ) {
        if (mediaKind == null) {
            throw new ResponseStatusException(HttpStatus.BAD_REQUEST, "mediaType is required");
        }
        if (status == null) {
            throw new ResponseStatusException(HttpStatus.BAD_REQUEST, "status is required");
        }
        int safePage = Math.max(0, page);
        int safeSize = Math.min(50, Math.max(1, size));
        long total = countPageRows(userId, mediaKind, status);
        int totalPages = (int) Math.ceil(total / (double) safeSize);
        if (total == 0) {
            return new PagedResponse<>(List.of(), safePage, safeSize, 0L, 0, true);
        }

        String orderExpression = profileLibrarySortExpression(sort);
        String orderDirection = profileLibrarySortDirection(direction);
        String pageSql = """
                select le.id
                from public.library_entries le
                join public.media m on m.id = le.media_id
                where le.user_id = ?
                  and le.status = ?::public.library_status
                  and m.media_type = ?::public.media_type
                order by %s %s nulls last, le.last_interacted_at desc, le.id desc
                limit ? offset ?
                """.formatted(orderExpression, orderDirection);
        List<UUID> entryIds = jdbcTemplate.query(
                pageSql,
                (rs, rowNum) -> rs.getObject("id", UUID.class),
                userId,
                status.name(),
                mediaKind.name(),
                safeSize,
                safePage * safeSize
        );
        List<LibraryItemDetailResponse> content = toDetailResponses(
                entriesInIdOrder(entryIds),
                mediaKind,
                false,
                false
        );
        return new PagedResponse<>(
                content,
                safePage,
                safeSize,
                total,
                totalPages,
                safePage + 1 >= totalPages
        );
    }

    private long countPageRows(UUID userId, MediaKind mediaKind, LibraryStatus status) {
        Long total = jdbcTemplate.queryForObject(
                """
                select count(*)
                from public.library_entries le
                join public.media m on m.id = le.media_id
                where le.user_id = ?
                  and le.status = ?::public.library_status
                  and m.media_type = ?::public.media_type
                """,
                Long.class,
                userId,
                status.name(),
                mediaKind.name()
        );
        return total == null ? 0L : total;
    }

    private List<LibraryEntryEntity> entriesInIdOrder(List<UUID> entryIds) {
        if (entryIds.isEmpty()) {
            return List.of();
        }
        Map<UUID, LibraryEntryEntity> byId = libraryEntryRepository.findAllById(entryIds)
                .stream()
                .collect(Collectors.toMap(LibraryEntryEntity::getId, e -> e, (a, b) -> a, HashMap::new));
        return entryIds.stream()
                .map(byId::get)
                .filter(Objects::nonNull)
                .toList();
    }

    private String profileLibrarySortExpression(String raw) {
        String normalized = raw == null || raw.isBlank() ? "default" : raw.trim().toLowerCase();
        return switch (normalized) {
            case "default" -> "le.last_interacted_at";
            case "release" -> "coalesce(m.release_date, make_date(m.release_year, 1, 1))";
            case "watched" -> """
                    case
                        when le.status = 'completed' then le.completed_at
                        when le.status in ('watching', 'paused', 'dropped') then le.started_at
                        else null
                    end""";
            case "rating" -> "le.score";
            default -> throw new ResponseStatusException(HttpStatus.BAD_REQUEST, "Unsupported sort: " + raw);
        };
    }

    private String profileLibrarySortDirection(String raw) {
        String normalized = raw == null || raw.isBlank() ? "desc" : raw.trim().toLowerCase();
        return switch (normalized) {
            case "asc" -> "asc";
            case "desc" -> "desc";
            default -> throw new ResponseStatusException(HttpStatus.BAD_REQUEST, "Unsupported direction: " + raw);
        };
    }

    private List<LibraryItemDetailResponse> toDetailResponses(
            List<LibraryEntryEntity> entries,
            MediaKind mediaKindFilter
    ) {
        return toDetailResponses(entries, mediaKindFilter, true);
    }

    private List<LibraryItemDetailResponse> toDetailResponses(
            List<LibraryEntryEntity> entries,
            MediaKind mediaKindFilter,
            boolean sortByLastInteracted
    ) {
        return toDetailResponses(entries, mediaKindFilter, sortByLastInteracted, true);
    }

    private List<LibraryItemDetailResponse> toDetailResponses(
            List<LibraryEntryEntity> entries,
            MediaKind mediaKindFilter,
            boolean sortByLastInteracted,
            boolean includeCatalogEnrichment
    ) {
        if (entries.isEmpty()) return List.of();

        List<UUID> mediaIds = entries.stream().map(LibraryEntryEntity::getMediaId).toList();
        Map<UUID, MediaEntity> mediaById = mediaRepository.findAllById(mediaIds).stream()
                .collect(Collectors.toMap(MediaEntity::getId, m -> m, (a, b) -> a, HashMap::new));

        List<UUID> entryIds = entries.stream().map(LibraryEntryEntity::getId).toList();
        Map<UUID, List<com.quacktrack.entity.SeasonProgressEntity>> seasonsByEntry = new HashMap<>();
        for (var s : seasonProgressRepository.findByLibraryEntryIdInOrderBySeasonNumberAsc(entryIds)) {
            seasonsByEntry.computeIfAbsent(s.getLibraryEntryId(), k -> new java.util.ArrayList<>()).add(s);
        }
        Map<UUID, Integer> watchedByEntry = new HashMap<>();
        for (Object[] row : episodeProgressRepository.countWatchedByLibraryEntryIds(entryIds)) {
            watchedByEntry.put((UUID) row[0], ((Number) row[1]).intValue());
        }
        Map<UUID, Map<Integer, Integer>> seasonRewatchesByEntry = new HashMap<>();
        if (rewatchPassRepository != null) {
            List<Object[]> rows = rewatchPassRepository.countCompletedSeasonRewatchesByLibraryEntryIds(entryIds);
            if (rows == null) {
                rows = List.of();
            }
            for (Object[] row : rows) {
                UUID libraryEntryId = (UUID) row[0];
                int seasonNumber = ((Number) row[1]).intValue();
                int count = ((Number) row[2]).intValue();
                seasonRewatchesByEntry
                        .computeIfAbsent(libraryEntryId, k -> new HashMap<>())
                        .merge(seasonNumber, count, Math::max);
            }
        }
        Map<UUID, Integer> movieRewatchesByEntry = new HashMap<>();
        if (rewatchPassRepository != null && !includeCatalogEnrichment) {
            List<Object[]> rows = rewatchPassRepository.countCompletedMovieRewatchesByLibraryEntryIds(entryIds);
            if (rows == null) {
                rows = List.of();
            }
            for (Object[] row : rows) {
                movieRewatchesByEntry.put((UUID) row[0], ((Number) row[1]).intValue());
            }
        }

        var responses = entries.stream()
                .map(e -> {
                    MediaEntity m = mediaById.get(e.getMediaId());
                    if (m == null) return null;
                    if (mediaKindFilter != null && m.getMediaType() != mediaKindFilter) return null;
                    if (includeCatalogEnrichment) {
                        m = withReleaseMetadata(m);
                    }
                    return toDetailResponse(
                            e,
                            m,
                            seasonsByEntry.getOrDefault(e.getId(), List.of()),
                            watchedByEntry.getOrDefault(e.getId(), 0),
                            seasonRewatchesByEntry.getOrDefault(e.getId(), Map.of()),
                            movieRewatchesByEntry.getOrDefault(e.getId(), 0),
                            includeCatalogEnrichment
                    );
                })
                .filter(r -> r != null)
                .toList();
        if (!sortByLastInteracted) {
            return responses;
        }
        return responses.stream()
                .sorted(Comparator.comparing(
                        LibraryItemDetailResponse::lastInteractedAt,
                        Comparator.nullsLast(Comparator.reverseOrder())))
                .toList();
    }

    private MediaEntity withReleaseMetadata(MediaEntity media) {
        if (media.getReleaseDate() != null && media.getReleaseYear() != null) {
            return media;
        }
        try {
            MediaEntity refreshed = mediaCatalogService.refreshMissingReleaseMetadata(media);
            return refreshed == null ? media : refreshed;
        } catch (RuntimeException ex) {
            return media;
        }
    }

    private LibraryItemDetailResponse toDetailResponse(
            LibraryEntryEntity entry,
            MediaEntity media,
            List<com.quacktrack.entity.SeasonProgressEntity> seasons,
            int watchedEpisodes,
            Map<Integer, Integer> seasonRewatchCounts,
            int movieRewatchCount,
            boolean includeCatalogEnrichment
    ) {
        SeasonCountSummary seasonCounts = includeCatalogEnrichment
                ? catalogSeasonCounts(media)
                : localSeasonCounts(media, seasons);
        List<LibraryItemDetailResponse.SeasonSummary> seasonSummaries = seasons.stream()
                .map(s -> new LibraryItemDetailResponse.SeasonSummary(
                        s.getSeasonNumber(),
                        s.getStatus() == null ? null : s.getStatus().name(),
                        s.getScore() == null ? null : s.getScore().doubleValue(),
                        s.isCompleted(),
                        s.getWatchedEpisodeCount(),
                        s.getTotalEpisodeCount(),
                        effectiveSeasonStartedAt(s) == null ? null : effectiveSeasonStartedAt(s).toString(),
                        s.isCompleted() && effectiveSeasonCompletedAt(s) != null
                                ? effectiveSeasonCompletedAt(s).toString()
                                : null,
                        seasonRewatchCounts.getOrDefault(s.getSeasonNumber(), 0)
                ))
                .toList();
        String[] genres = media.getGenres();
        List<String> genreList = genres == null ? List.of() : java.util.Arrays.asList(genres);
        Boolean hasUnwatchedAiredEpisode = null;
        if (includeCatalogEnrichment
                && media.getMediaType() == MediaKind.tv
                && entry.getStatus() == LibraryStatus.watching) {
            hasUnwatchedAiredEpisode =
                    findNextAiredEpisode(entry.getId(), (int) media.getTmdbId(), media.getMediaVariant()) != null;
        }
        LibraryItemDetailResponse.ActiveRewatchSummary activeRewatch = includeCatalogEnrichment
                ? activeRewatchSummary(entry.getId(), (int) media.getTmdbId(), seasons)
                : null;
        return new LibraryItemDetailResponse(
                media.getMediaType().name(),
                media.getTmdbId(),
                media.getTitle(),
                media.getReleaseYear(),
                media.getReleaseDate() == null ? null : media.getReleaseDate().toString(),
                seasonCounts.seasonCount(),
                seasonCounts.airedSeasonCount(),
                media.getPosterPath(),
                media.getBackdropPath(),
                media.getRating10() == null ? null : media.getRating10().doubleValue(),
                entry.getStatus() == null ? null : entry.getStatus().name(),
                entry.isFavorite(),
                entry.getScore() == null ? null : entry.getScore().doubleValue(),
                entry.getStartedAt() == null ? null : entry.getStartedAt().toString(),
                entry.getCompletedAt() == null ? null : entry.getCompletedAt().toString(),
                entry.getLastInteractedAt() == null ? null : entry.getLastInteractedAt().toString(),
                seasonSummaries,
                watchedEpisodes,
                includeCatalogEnrichment
                        ? rewatchCountForMedia(entry, media)
                        : localRewatchCountForMedia(entry, media, seasons, seasonRewatchCounts, movieRewatchCount),
                activeRewatch,
                genreList,
                hasUnwatchedAiredEpisode,
                media.getMediaVariant().name(),
                parentTitle(media)
        );
    }

    private record SeasonCountSummary(Integer seasonCount, Integer airedSeasonCount) {
    }

    private SeasonCountSummary localSeasonCounts(
            MediaEntity media,
            List<com.quacktrack.entity.SeasonProgressEntity> seasons
    ) {
        if (media == null || media.getMediaType() != MediaKind.tv || media.getMediaVariant() == MediaVariant.specials) {
            return new SeasonCountSummary(null, null);
        }
        SeasonCountSummary cachedCounts = metadataSeasonCounts(media);
        if (cachedCounts != null) {
            if (cachedCounts.airedSeasonCount() == null) {
                SeasonCountSummary refreshedCounts = catalogSeasonCounts(media);
                if (hasSeasonCounts(refreshedCounts)) {
                    return new SeasonCountSummary(
                            refreshedCounts.seasonCount() == null
                                    ? cachedCounts.seasonCount()
                                    : refreshedCounts.seasonCount(),
                            refreshedCounts.airedSeasonCount()
                    );
                }
            }
            return cachedCounts;
        }
        int knownNormalSeasons = (int) seasons.stream()
                .filter(s -> s.getSeasonNumber() > 0)
                .map(com.quacktrack.entity.SeasonProgressEntity::getSeasonNumber)
                .distinct()
                .count();
        return knownNormalSeasons <= 0
                ? new SeasonCountSummary(null, null)
                : new SeasonCountSummary(knownNormalSeasons, knownNormalSeasons);
    }

    private boolean hasSeasonCounts(SeasonCountSummary counts) {
        return counts != null && (counts.seasonCount() != null || counts.airedSeasonCount() != null);
    }

    private SeasonCountSummary metadataSeasonCounts(MediaEntity media) {
        String metadata = media.getMetadata();
        if (metadata == null || metadata.isBlank()) {
            return null;
        }
        try {
            JsonNode root = JSON.readTree(metadata);
            Integer seasonCount = metadataInt(root, "seasonCount", "season_count", "number_of_seasons");
            Integer airedSeasonCount = metadataInt(root, "airedSeasonCount", "aired_season_count");
            if (seasonCount == null && airedSeasonCount == null) {
                return null;
            }
            return new SeasonCountSummary(seasonCount, airedSeasonCount);
        } catch (Exception ex) {
            return null;
        }
    }

    private Integer metadataInt(JsonNode root, String... fields) {
        if (root == null || root.isMissingNode() || root.isNull()) {
            return null;
        }
        for (String field : fields) {
            JsonNode value = root.path(field);
            if (value.isNumber() && value.asInt() > 0) {
                return value.asInt();
            }
        }
        return null;
    }

    private SeasonCountSummary catalogSeasonCounts(MediaEntity media) {
        if (media == null || media.getMediaType() != MediaKind.tv || media.getMediaVariant() == MediaVariant.specials) {
            return new SeasonCountSummary(null, null);
        }
        try {
            var detail = catalogService.getMediaDetail("tv", (int) media.getTmdbId());
            if (detail == null || detail.seasonCount() == null || detail.seasonCount() <= 0) {
                return new SeasonCountSummary(null, null);
            }
            return new SeasonCountSummary(detail.seasonCount(), airedSeasonCount(detail.seasons()));
        } catch (RuntimeException ex) {
            return new SeasonCountSummary(null, null);
        }
    }

    private int localRewatchCountForMedia(
            LibraryEntryEntity entry,
            MediaEntity media,
            List<com.quacktrack.entity.SeasonProgressEntity> seasons,
            Map<Integer, Integer> seasonRewatchCounts,
            int movieRewatchCount
    ) {
        if (entry == null || media == null) return 0;
        if (media.getMediaType() == MediaKind.movie) {
            return movieRewatchCount;
        }
        if (media.getMediaVariant() == MediaVariant.specials) {
            return seasonRewatchCounts.getOrDefault(0, 0);
        }
        List<Integer> knownNormalSeasons = seasons.stream()
                .map(com.quacktrack.entity.SeasonProgressEntity::getSeasonNumber)
                .filter(seasonNumber -> seasonNumber > 0)
                .distinct()
                .toList();
        if (knownNormalSeasons.isEmpty()) return 0;
        int min = Integer.MAX_VALUE;
        for (Integer seasonNumber : knownNormalSeasons) {
            min = Math.min(min, seasonRewatchCounts.getOrDefault(seasonNumber, 0));
        }
        return min == Integer.MAX_VALUE ? 0 : min;
    }

    private Integer airedSeasonCount(List<com.quacktrack.dto.response.MediaSeasonResponse> seasons) {
        if (seasons == null || seasons.isEmpty()) return 0;
        java.time.LocalDate today = java.time.LocalDate.now();
        int count = 0;
        for (var season : seasons) {
            if (season.seasonNumber() == null || season.seasonNumber() <= 0) continue;
            String airDate = season.airDate();
            if (airDate == null || airDate.isBlank()) continue;
            try {
                if (!java.time.LocalDate.parse(airDate).isAfter(today)) {
                    count++;
                }
            } catch (java.time.format.DateTimeParseException ignored) {
                // Ignore incomplete or malformed dates from upstream metadata.
            }
        }
        return count;
    }

    private Optional<LibraryEntryEntity> findEntry(UUID userId, MediaKind kind, long tmdbId) {
        return findEntry(userId, kind, tmdbId, MediaVariant.main);
    }

    private Optional<LibraryEntryEntity> findEntry(UUID userId, MediaKind kind, long tmdbId, MediaVariant variant) {
        return findMedia(kind, tmdbId, variant)
                .flatMap(m -> libraryEntryRepository.findByUserIdAndMediaId(userId, m.getId()));
    }

    private Optional<MediaEntity> findMedia(MediaKind kind, long tmdbId) {
        return findMedia(kind, tmdbId, MediaVariant.main);
    }

    private Optional<MediaEntity> findMedia(MediaKind kind, long tmdbId, MediaVariant variant) {
        if (variant == MediaVariant.main) {
            return mediaRepository.findByMediaTypeAndTmdbId(kind, tmdbId);
        }
        return mediaRepository.findByMediaTypeAndTmdbIdAndMediaVariant(kind, tmdbId, variant);
    }

    private MediaEntity resolveOrCreate(MediaKind kind, long tmdbId, MediaVariant variant) {
        if (variant == MediaVariant.main) {
            return mediaCatalogService.resolveOrCreate(kind, tmdbId);
        }
        return mediaCatalogService.resolveOrCreate(kind, tmdbId, variant);
    }

    private LibraryItemResponse toLibraryResponse(String mediaType, long tmdbId, LibraryEntryEntity entry) {
        return toLibraryResponse(mediaType, tmdbId, MediaVariant.main, entry);
    }

    private LibraryItemResponse toLibraryResponse(String mediaType, long tmdbId, MediaVariant variant, LibraryEntryEntity entry) {
        return new LibraryItemResponse(
                mediaType,
                tmdbId,
                entry.getStatus() == null ? null : entry.getStatus().name(),
                entry.isFavorite(),
                entry.getScore() == null ? null : entry.getScore().doubleValue(),
                entry.getStartedAt() == null ? null : entry.getStartedAt().toString(),
                entry.getCompletedAt() == null ? null : entry.getCompletedAt().toString(),
                "tv".equals(mediaType)
                        ? variant == MediaVariant.specials
                                ? seasonRewatchCount(entry.getId(), 0)
                                : showRewatchCount(entry.getId(), (int) tmdbId)
                        : movieRewatchCount(entry.getId()),
                variant.name()
        );
    }

    private LibraryItemResponse emptyLibraryResponse(String mediaType, long tmdbId) {
        return emptyLibraryResponse(mediaType, tmdbId, MediaVariant.main);
    }

    private LibraryItemResponse emptyLibraryResponse(String mediaType, long tmdbId, MediaVariant variant) {
        return new LibraryItemResponse(mediaType, tmdbId, null, false, null, null, null, 0, variant.name());
    }

    private OffsetDateTime effectiveSeasonStartedAt(SeasonProgressEntity season) {
        if (season == null) return null;
        return season.getStartedAtOverride() != null
                ? season.getStartedAtOverride()
                : season.getFirstWatchedAt();
    }

    private OffsetDateTime effectiveSeasonCompletedAt(SeasonProgressEntity season) {
        if (season == null) return null;
        return season.getCompletedAtOverride() != null
                ? season.getCompletedAtOverride()
                : season.getLastWatchedAt();
    }

    private SeasonEntryResponse toSeasonResponse(String mediaType, long tmdbId, SeasonProgressEntity season) {
        OffsetDateTime startedAt = effectiveSeasonStartedAt(season);
        OffsetDateTime completedAt = isSeasonCompleteForRewatch(season) ? effectiveSeasonCompletedAt(season) : null;
        return new SeasonEntryResponse(
                mediaType,
                tmdbId,
                season.getSeasonNumber(),
                season.getStatus() == null ? null : season.getStatus().name(),
                season.getScore() == null ? null : season.getScore().doubleValue(),
                season.getWatchedEpisodeCount(),
                season.getTotalEpisodeCount(),
                isSeasonCompleteForRewatch(season),
                startedAt == null ? null : startedAt.toString(),
                completedAt == null ? null : completedAt.toString(),
                season.getRewatches()
        );
    }

    private SeasonEntryResponse emptySeasonResponse(String mediaType, long tmdbId, int seasonNumber) {
        return new SeasonEntryResponse(mediaType, tmdbId, seasonNumber, null, null, 0, null, false, null, null, 0);
    }

    private MediaKind parseMediaKind(String raw) {
        try {
            return MediaKind.fromString(raw);
        } catch (IllegalArgumentException ex) {
            throw new ResponseStatusException(HttpStatus.BAD_REQUEST, "Unsupported mediaType: " + raw);
        }
    }

    private MediaVariant parseMediaVariant(String raw) {
        try {
            MediaVariant variant = MediaVariant.fromString(raw);
            if (variant == MediaVariant.specials) {
                return variant;
            }
            return MediaVariant.main;
        } catch (IllegalArgumentException exception) {
            throw new ResponseStatusException(HttpStatus.BAD_REQUEST, "Unsupported media variant");
        }
    }

    private int normalizeSeasonForVariant(MediaVariant variant, int seasonNumber) {
        if (variant == MediaVariant.specials) {
            return 0;
        }
        return seasonNumber;
    }

    private String parentTitle(MediaEntity media) {
        if (media == null || media.getMediaVariant() != MediaVariant.specials) {
            return null;
        }
        String title = media.getTitle();
        if (title == null) {
            return null;
        }
        String suffix = ": Specials";
        return title.endsWith(suffix) ? title.substring(0, title.length() - suffix.length()) : null;
    }

    private LibraryStatus parseStatus(String raw) {
        if (raw == null || raw.isBlank()) return null;
        try {
            return LibraryStatus.fromString(raw);
        } catch (IllegalArgumentException ex) {
            throw new ResponseStatusException(HttpStatus.BAD_REQUEST, "Unsupported status: " + raw);
        }
    }

    private void requireTv(MediaKind kind) {
        if (kind != MediaKind.tv) {
            throw new ResponseStatusException(HttpStatus.BAD_REQUEST, "Episodes/seasons are TV-only");
        }
    }

    private OffsetDateTime parseDateTime(String raw) {
        if (raw == null || raw.isBlank()) return null;
        try {
            return OffsetDateTime.parse(raw);
        } catch (DateTimeParseException ex) {
            return null;
        }
    }
}
