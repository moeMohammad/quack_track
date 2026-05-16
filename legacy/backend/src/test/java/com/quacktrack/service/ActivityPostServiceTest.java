package com.quacktrack.service;

import static org.junit.jupiter.api.Assertions.assertEquals;
import static org.junit.jupiter.api.Assertions.assertTrue;
import static org.mockito.ArgumentMatchers.any;
import static org.mockito.ArgumentMatchers.eq;
import static org.mockito.Mockito.mock;
import static org.mockito.Mockito.verify;
import static org.mockito.Mockito.when;

import com.quacktrack.entity.ActivityEventEntity;
import com.quacktrack.entity.LibraryEntryEntity;
import com.quacktrack.entity.MediaEntity;
import com.quacktrack.entity.PostEntity;
import com.quacktrack.entity.enums.ActivityType;
import com.quacktrack.entity.enums.LibraryStatus;
import com.quacktrack.entity.enums.MediaKind;
import com.quacktrack.repository.ActivityEventRepository;
import com.quacktrack.repository.PostRepository;
import java.time.OffsetDateTime;
import java.util.List;
import java.util.Optional;
import java.util.UUID;
import org.junit.jupiter.api.Test;
import org.mockito.ArgumentCaptor;
import org.springframework.test.util.ReflectionTestUtils;

class ActivityPostServiceTest {

    @Test
    void groupedEpisodeWatchedPostCollapsesConsecutiveRangesIntoOneActivity() {
        PostRepository postRepository = mock(PostRepository.class);
        ActivityEventRepository activityEventRepository = mock(ActivityEventRepository.class);
        ActivityPostService service = new ActivityPostService(postRepository, activityEventRepository);

        UUID userId = UUID.randomUUID();
        UUID mediaId = UUID.randomUUID();
        UUID entryId = UUID.randomUUID();
        UUID postId = UUID.randomUUID();
        MediaEntity media = new MediaEntity(MediaKind.tv, 202, "Northwind");
        ReflectionTestUtils.setField(media, "id", mediaId);
        LibraryEntryEntity entry = new LibraryEntryEntity(userId, mediaId, LibraryStatus.watching);
        ReflectionTestUtils.setField(entry, "id", entryId);

        when(postRepository.save(any(PostEntity.class))).thenAnswer(invocation -> {
            PostEntity post = invocation.getArgument(0);
            ReflectionTestUtils.setField(post, "id", postId);
            return post;
        });

        String summary = service.postEpisodesWatched(userId, media, entry, 1, List.of(3, 4, 5, 8));

        ArgumentCaptor<PostEntity> postCaptor = ArgumentCaptor.forClass(PostEntity.class);
        ArgumentCaptor<ActivityEventEntity> eventCaptor = ArgumentCaptor.forClass(ActivityEventEntity.class);
        verify(postRepository).save(postCaptor.capture());
        verify(activityEventRepository).save(eventCaptor.capture());

        assertEquals("Watched Season 1 Episodes 3-5, 8 of Northwind", summary);
        assertEquals(summary, postCaptor.getValue().getBody());
        assertEquals(ActivityType.episode_watched, eventCaptor.getValue().getActivityType());
        assertEquals(1, eventCaptor.getValue().getSeasonNumber());
        assertEquals(3, eventCaptor.getValue().getEpisodeNumber());
        assertTrue(eventCaptor.getValue().getMetadata().contains("\"episodeNumbers\":[3,4,5,8]"));
    }

    @Test
    void watchedEpisodePostsMergeIntoRecentSameSeasonActivityWhenRequestsArriveSeparately() {
        PostRepository postRepository = mock(PostRepository.class);
        ActivityEventRepository activityEventRepository = mock(ActivityEventRepository.class);
        ActivityPostService service = new ActivityPostService(postRepository, activityEventRepository);

        UUID userId = UUID.randomUUID();
        UUID mediaId = UUID.randomUUID();
        UUID entryId = UUID.randomUUID();
        UUID postId = UUID.randomUUID();
        MediaEntity media = new MediaEntity(MediaKind.tv, 202, "Northwind");
        ReflectionTestUtils.setField(media, "id", mediaId);
        LibraryEntryEntity entry = new LibraryEntryEntity(userId, mediaId, LibraryStatus.watching);
        ReflectionTestUtils.setField(entry, "id", entryId);
        PostEntity existingPost = new PostEntity(
                userId,
                mediaId,
                "Watched Season 1 Episode 4 of Northwind"
        );
        ReflectionTestUtils.setField(existingPost, "id", postId);
        ActivityEventEntity existingEvent = new ActivityEventEntity(userId, ActivityType.episode_watched);
        existingEvent.setMediaId(mediaId);
        existingEvent.setLibraryEntryId(entryId);
        existingEvent.setPostId(postId);
        existingEvent.setSeasonNumber(1);
        existingEvent.setEpisodeNumber(4);
        existingEvent.setMetadata("{\"scope\":\"episode_range\",\"seasonNumber\":1,\"episodeNumbers\":[4]}");

        when(activityEventRepository
                .findFirstByActorIdAndActivityTypeAndMediaIdAndLibraryEntryIdAndSeasonNumberAndCreatedAtAfterOrderByCreatedAtDesc(
                        eq(userId),
                        eq(ActivityType.episode_watched),
                        eq(mediaId),
                        eq(entryId),
                        eq(1),
                        any(OffsetDateTime.class)
                ))
                .thenReturn(Optional.of(existingEvent));
        when(postRepository.findById(postId)).thenReturn(Optional.of(existingPost));
        when(postRepository.save(any(PostEntity.class))).thenAnswer(invocation -> invocation.getArgument(0));
        when(activityEventRepository.save(any(ActivityEventEntity.class)))
                .thenAnswer(invocation -> invocation.getArgument(0));

        String summary = service.postEpisodesWatched(userId, media, entry, 1, List.of(5, 6));

        assertEquals("Watched Season 1 Episodes 4-6 of Northwind", summary);
        assertEquals(summary, existingPost.getBody());
        assertEquals(4, existingEvent.getEpisodeNumber());
        assertTrue(existingEvent.getMetadata().contains("\"episodeNumbers\":[4,5,6]"));
        verify(postRepository).findById(postId);
        verify(postRepository).save(existingPost);
        verify(activityEventRepository).save(existingEvent);
    }
}
