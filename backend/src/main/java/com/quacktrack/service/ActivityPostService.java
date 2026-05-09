package com.quacktrack.service;

import com.quacktrack.entity.ActivityEventEntity;
import com.quacktrack.entity.LibraryEntryEntity;
import com.quacktrack.entity.MediaEntity;
import com.quacktrack.entity.PostEntity;
import com.quacktrack.entity.enums.ActivityType;
import com.quacktrack.entity.enums.LibraryStatus;
import com.quacktrack.entity.enums.MediaKind;
import com.quacktrack.repository.ActivityEventRepository;
import com.quacktrack.repository.PostRepository;
import java.time.Duration;
import java.time.OffsetDateTime;
import java.util.ArrayList;
import java.util.LinkedHashSet;
import java.util.List;
import java.util.Optional;
import java.util.UUID;
import org.springframework.stereotype.Service;
import org.springframework.transaction.annotation.Transactional;
import tools.jackson.databind.JsonNode;
import tools.jackson.databind.ObjectMapper;

/**
 * Emits auto-generated posts and activity events when a user's library
 * status changes, when a season's status changes, or when an episode is
 * first marked watched. The post body is the predicate only — the feed
 * renders it as "{username} {body}" using the post's author.
 */
@Service
public class ActivityPostService {

    private static final Duration EPISODE_ACTIVITY_MERGE_WINDOW = Duration.ofMinutes(2);
    private static final ObjectMapper JSON = new ObjectMapper();

    private final PostRepository postRepository;
    private final ActivityEventRepository activityEventRepository;

    public ActivityPostService(
            PostRepository postRepository,
            ActivityEventRepository activityEventRepository
    ) {
        this.postRepository = postRepository;
        this.activityEventRepository = activityEventRepository;
    }

    @Transactional
    public void postLibraryStatusChange(
            UUID userId,
            MediaEntity media,
            LibraryEntryEntity entry,
            LibraryStatus previousStatus,
            LibraryStatus newStatus
    ) {
        if (newStatus == null || newStatus == previousStatus) return;
        String body = capitalize(libraryStatusBody(media, newStatus));
        PostEntity post = postRepository.save(new PostEntity(userId, media.getId(), body));
        ActivityEventEntity event = new ActivityEventEntity(userId, ActivityType.status_changed);
        event.setMediaId(media.getId());
        event.setLibraryEntryId(entry.getId());
        event.setPostId(post.getId());
        event.setMetadata(String.format(
                "{\"status\":\"%s\",\"previousStatus\":%s}",
                newStatus.name(),
                previousStatus == null ? "null" : "\"" + previousStatus.name() + "\""
        ));
        activityEventRepository.save(event);
    }

    @Transactional
    public void postSeasonStatusChange(
            UUID userId,
            MediaEntity media,
            LibraryEntryEntity entry,
            int seasonNumber,
            LibraryStatus previousStatus,
            LibraryStatus newStatus
    ) {
        if (newStatus == null || newStatus == previousStatus) return;
        String body = capitalize(seasonStatusBody(media, seasonNumber, newStatus));
        PostEntity post = postRepository.save(new PostEntity(userId, media.getId(), body));
        ActivityEventEntity event = new ActivityEventEntity(userId, ActivityType.status_changed);
        event.setMediaId(media.getId());
        event.setLibraryEntryId(entry.getId());
        event.setPostId(post.getId());
        // NOTE: season_number/episode_number must both be null or both non-null per
        // the activity_events_episode_pair check constraint. Season-scope is encoded
        // in metadata instead.
        event.setMetadata(String.format(
                "{\"status\":\"%s\",\"previousStatus\":%s,\"scope\":\"season\",\"seasonNumber\":%d}",
                newStatus.name(),
                previousStatus == null ? "null" : "\"" + previousStatus.name() + "\"",
                seasonNumber
        ));
        activityEventRepository.save(event);
    }

    @Transactional
    public void postEpisodeWatched(
            UUID userId,
            MediaEntity media,
            LibraryEntryEntity entry,
            int seasonNumber,
            int episodeNumber
    ) {
        postEpisodesWatched(userId, media, entry, seasonNumber, List.of(episodeNumber));
    }

    @Transactional
    public String postEpisodesWatched(
            UUID userId,
            MediaEntity media,
            LibraryEntryEntity entry,
            int seasonNumber,
            List<Integer> episodeNumbers
    ) {
        List<Integer> normalized = normalizeEpisodeNumbers(episodeNumbers);
        if (normalized.isEmpty()) return null;
        return postEpisodeRangeActivity(
                userId,
                media,
                entry,
                ActivityType.episode_watched,
                "Watched",
                seasonNumber,
                normalized
        );
    }

    @Transactional
    public void postMovieRewatched(UUID userId, MediaEntity media, LibraryEntryEntity entry) {
        String body = "Rewatched " + media.getTitle();
        PostEntity post = postRepository.save(new PostEntity(userId, media.getId(), body));
        ActivityEventEntity event = new ActivityEventEntity(userId, ActivityType.movie_rewatched);
        event.setMediaId(media.getId());
        event.setLibraryEntryId(entry.getId());
        event.setPostId(post.getId());
        activityEventRepository.save(event);
    }

    @Transactional
    public void postEpisodeRewatched(
            UUID userId,
            MediaEntity media,
            LibraryEntryEntity entry,
            int seasonNumber,
            int episodeNumber
    ) {
        postEpisodesRewatched(userId, media, entry, seasonNumber, List.of(episodeNumber));
    }

    @Transactional
    public String postEpisodesRewatched(
            UUID userId,
            MediaEntity media,
            LibraryEntryEntity entry,
            int seasonNumber,
            List<Integer> episodeNumbers
    ) {
        List<Integer> normalized = normalizeEpisodeNumbers(episodeNumbers);
        if (normalized.isEmpty()) return null;
        return postEpisodeRangeActivity(
                userId,
                media,
                entry,
                ActivityType.episode_rewatched,
                "Rewatched",
                seasonNumber,
                normalized
        );
    }

    private String postEpisodeRangeActivity(
            UUID userId,
            MediaEntity media,
            LibraryEntryEntity entry,
            ActivityType activityType,
            String action,
            int seasonNumber,
            List<Integer> episodeNumbers
    ) {
        Optional<String> merged = mergeIntoRecentEpisodeActivity(
                userId,
                media,
                entry,
                activityType,
                action,
                seasonNumber,
                episodeNumbers
        );
        if (merged.isPresent()) {
            return merged.get();
        }

        String body = episodeRangeBody(action, media, seasonNumber, episodeNumbers);
        PostEntity post = postRepository.save(new PostEntity(userId, media.getId(), body));
        ActivityEventEntity event = new ActivityEventEntity(userId, activityType);
        event.setMediaId(media.getId());
        event.setLibraryEntryId(entry.getId());
        event.setPostId(post.getId());
        event.setSeasonNumber(seasonNumber);
        event.setEpisodeNumber(episodeNumbers.getFirst());
        event.setMetadata(episodeRangeMetadata(seasonNumber, episodeNumbers));
        activityEventRepository.save(event);
        return body;
    }

    @Transactional
    public void postSeasonRewatched(
            UUID userId,
            MediaEntity media,
            LibraryEntryEntity entry,
            int seasonNumber
    ) {
        String body = String.format("Rewatched Season %d of %s", seasonNumber, media.getTitle());
        PostEntity post = postRepository.save(new PostEntity(userId, media.getId(), body));
        ActivityEventEntity event = new ActivityEventEntity(userId, ActivityType.season_rewatched);
        event.setMediaId(media.getId());
        event.setLibraryEntryId(entry.getId());
        event.setPostId(post.getId());
        event.setMetadata(String.format(
                "{\"scope\":\"season\",\"seasonNumber\":%d}",
                seasonNumber
        ));
        activityEventRepository.save(event);
    }

    @Transactional
    public void postShowRewatched(UUID userId, MediaEntity media, LibraryEntryEntity entry) {
        String body = "Rewatched " + media.getTitle();
        PostEntity post = postRepository.save(new PostEntity(userId, media.getId(), body));
        ActivityEventEntity event = new ActivityEventEntity(userId, ActivityType.show_rewatched);
        event.setMediaId(media.getId());
        event.setLibraryEntryId(entry.getId());
        event.setPostId(post.getId());
        event.setMetadata("{\"scope\":\"show\"}");
        activityEventRepository.save(event);
    }

    private String libraryStatusBody(MediaEntity media, LibraryStatus status) {
        boolean movie = media.getMediaType() == MediaKind.movie;
        String title = media.getTitle();
        return switch (status) {
            case watching -> "started watching " + title;
            case completed -> movie ? "watched " + title : "completed " + title;
            case planning -> "plans to watch " + title;
            case paused -> "paused " + title;
            case dropped -> "dropped " + title;
        };
    }

    private String capitalize(String s) {
        if (s == null || s.isEmpty()) return s;
        return Character.toUpperCase(s.charAt(0)) + s.substring(1);
    }

    private String seasonStatusBody(MediaEntity media, int seasonNumber, LibraryStatus status) {
        String title = media.getTitle();
        return switch (status) {
            case watching -> String.format("started watching Season %d of %s", seasonNumber, title);
            case completed -> String.format("completed Season %d of %s", seasonNumber, title);
            case planning -> String.format("plans to watch %s Season %d", title, seasonNumber);
            case paused -> String.format("paused Season %d of %s", seasonNumber, title);
            case dropped -> String.format("dropped Season %d of %s", seasonNumber, title);
        };
    }

    private List<Integer> normalizeEpisodeNumbers(List<Integer> episodeNumbers) {
        if (episodeNumbers == null || episodeNumbers.isEmpty()) {
            return List.of();
        }
        return episodeNumbers.stream()
                .filter(number -> number != null && number > 0)
                .distinct()
                .sorted()
                .toList();
    }

    private Optional<String> mergeIntoRecentEpisodeActivity(
            UUID userId,
            MediaEntity media,
            LibraryEntryEntity entry,
            ActivityType activityType,
            String action,
            int seasonNumber,
            List<Integer> episodeNumbers
    ) {
        return activityEventRepository
                .findFirstByActorIdAndActivityTypeAndMediaIdAndLibraryEntryIdAndSeasonNumberAndCreatedAtAfterOrderByCreatedAtDesc(
                        userId,
                        activityType,
                        media.getId(),
                        entry.getId(),
                        seasonNumber,
                        OffsetDateTime.now().minus(EPISODE_ACTIVITY_MERGE_WINDOW)
                )
                .flatMap(event -> mergeEpisodeEventPost(event, media, action, seasonNumber, episodeNumbers));
    }

    private Optional<String> mergeEpisodeEventPost(
            ActivityEventEntity event,
            MediaEntity media,
            String action,
            int seasonNumber,
            List<Integer> episodeNumbers
    ) {
        if (event.getPostId() == null) {
            return Optional.empty();
        }
        return postRepository.findById(event.getPostId())
                .filter(post -> post.getDeletedAt() == null)
                .map(post -> {
                    List<Integer> mergedEpisodes = mergedEpisodeNumbers(event, episodeNumbers);
                    String body = episodeRangeBody(action, media, seasonNumber, mergedEpisodes);
                    post.setBody(body);
                    postRepository.save(post);
                    event.setEpisodeNumber(mergedEpisodes.getFirst());
                    event.setMetadata(episodeRangeMetadata(seasonNumber, mergedEpisodes));
                    activityEventRepository.save(event);
                    return body;
                });
    }

    private List<Integer> mergedEpisodeNumbers(ActivityEventEntity event, List<Integer> episodeNumbers) {
        LinkedHashSet<Integer> numbers = new LinkedHashSet<>(eventEpisodeNumbers(event));
        numbers.addAll(episodeNumbers);
        return normalizeEpisodeNumbers(new ArrayList<>(numbers));
    }

    private List<Integer> eventEpisodeNumbers(ActivityEventEntity event) {
        LinkedHashSet<Integer> numbers = new LinkedHashSet<>();
        String metadata = event.getMetadata();
        if (metadata != null && !metadata.isBlank()) {
            try {
                JsonNode episodeNumbers = JSON.readTree(metadata).path("episodeNumbers");
                if (episodeNumbers.isArray()) {
                    episodeNumbers.forEach(number -> {
                        if (number.canConvertToInt()) {
                            numbers.add(number.asInt());
                        }
                    });
                }
            } catch (RuntimeException ignored) {
                // Fall back to the typed episode column for legacy/malformed metadata.
            }
        }
        if (numbers.isEmpty() && event.getEpisodeNumber() != null) {
            numbers.add(event.getEpisodeNumber());
        }
        return new ArrayList<>(numbers);
    }

    private String episodeRangeBody(
            String action,
            MediaEntity media,
            int seasonNumber,
            List<Integer> episodeNumbers
    ) {
        String episodeLabel = episodeNumbers.size() == 1
                ? "Episode " + episodeNumbers.getFirst()
                : "Episodes " + episodeRangeLabel(episodeNumbers);
        return String.format("%s Season %d %s of %s", action, seasonNumber, episodeLabel, media.getTitle());
    }

    private String episodeRangeLabel(List<Integer> episodeNumbers) {
        List<String> ranges = new ArrayList<>();
        int start = episodeNumbers.getFirst();
        int previous = start;
        for (int i = 1; i < episodeNumbers.size(); i++) {
            int current = episodeNumbers.get(i);
            if (current == previous + 1) {
                previous = current;
                continue;
            }
            ranges.add(formatRange(start, previous));
            start = current;
            previous = current;
        }
        ranges.add(formatRange(start, previous));
        return String.join(", ", ranges);
    }

    private String formatRange(int start, int finish) {
        return start == finish ? String.valueOf(start) : start + "-" + finish;
    }

    private String episodeRangeMetadata(int seasonNumber, List<Integer> episodeNumbers) {
        String numbers = episodeNumbers.stream()
                .map(String::valueOf)
                .reduce((left, right) -> left + "," + right)
                .orElse("");
        return String.format(
                "{\"scope\":\"episode_range\",\"seasonNumber\":%d,\"episodeNumbers\":[%s]}",
                seasonNumber,
                numbers
        );
    }
}
