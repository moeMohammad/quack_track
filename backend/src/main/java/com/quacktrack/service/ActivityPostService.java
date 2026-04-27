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
import java.util.UUID;
import org.springframework.stereotype.Service;
import org.springframework.transaction.annotation.Transactional;

/**
 * Emits auto-generated posts and activity events when a user's library
 * status changes, when a season's status changes, or when an episode is
 * first marked watched. The post body is the predicate only — the feed
 * renders it as "{username} {body}" using the post's author.
 */
@Service
public class ActivityPostService {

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
        String body = String.format(
                "Watched Season %d Episode %d of %s",
                seasonNumber, episodeNumber, media.getTitle());
        PostEntity post = postRepository.save(new PostEntity(userId, media.getId(), body));
        ActivityEventEntity event = new ActivityEventEntity(userId, ActivityType.episode_watched);
        event.setMediaId(media.getId());
        event.setLibraryEntryId(entry.getId());
        event.setPostId(post.getId());
        event.setSeasonNumber(seasonNumber);
        event.setEpisodeNumber(episodeNumber);
        activityEventRepository.save(event);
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
        String body = String.format(
                "Rewatched Season %d Episode %d of %s",
                seasonNumber, episodeNumber, media.getTitle());
        PostEntity post = postRepository.save(new PostEntity(userId, media.getId(), body));
        ActivityEventEntity event = new ActivityEventEntity(userId, ActivityType.episode_rewatched);
        event.setMediaId(media.getId());
        event.setLibraryEntryId(entry.getId());
        event.setPostId(post.getId());
        event.setSeasonNumber(seasonNumber);
        event.setEpisodeNumber(episodeNumber);
        activityEventRepository.save(event);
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
}
