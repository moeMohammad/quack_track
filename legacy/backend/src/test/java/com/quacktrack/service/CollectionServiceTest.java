package com.quacktrack.service;

import static org.junit.jupiter.api.Assertions.assertEquals;
import static org.junit.jupiter.api.Assertions.assertThrows;
import static org.junit.jupiter.api.Assertions.assertTrue;
import static org.mockito.ArgumentMatchers.any;
import static org.mockito.ArgumentMatchers.eq;
import static org.mockito.ArgumentMatchers.isNull;
import static org.mockito.Mockito.never;
import static org.mockito.Mockito.verify;
import static org.mockito.Mockito.when;

import com.quacktrack.dto.request.AddCollectionItemRequest;
import com.quacktrack.dto.request.CreateCollectionRequest;
import com.quacktrack.dto.request.ReorderCollectionItemsRequest;
import com.quacktrack.entity.CollectionEntity;
import com.quacktrack.entity.CollectionItemEntity;
import com.quacktrack.entity.LibraryEntryEntity;
import com.quacktrack.entity.MediaEntity;
import com.quacktrack.entity.UserEntity;
import com.quacktrack.entity.enums.LibraryStatus;
import com.quacktrack.entity.enums.MediaKind;
import com.quacktrack.repository.CollectionItemRepository;
import com.quacktrack.repository.CollectionRepository;
import com.quacktrack.repository.LibraryEntryRepository;
import com.quacktrack.repository.MediaRepository;
import com.quacktrack.repository.UserRepository;
import java.time.OffsetDateTime;
import java.util.List;
import java.util.Optional;
import java.util.UUID;
import org.junit.jupiter.api.Test;
import org.springframework.http.HttpStatus;
import org.springframework.test.util.ReflectionTestUtils;
import org.springframework.web.server.ResponseStatusException;

class CollectionServiceTest {

    private final CollectionRepository collectionRepository = org.mockito.Mockito.mock(CollectionRepository.class);
    private final CollectionItemRepository collectionItemRepository =
            org.mockito.Mockito.mock(CollectionItemRepository.class);
    private final UserRepository userRepository = org.mockito.Mockito.mock(UserRepository.class);
    private final MediaRepository mediaRepository = org.mockito.Mockito.mock(MediaRepository.class);
    private final MediaCatalogService mediaCatalogService = org.mockito.Mockito.mock(MediaCatalogService.class);
    private final LibraryEntryRepository libraryEntryRepository =
            org.mockito.Mockito.mock(LibraryEntryRepository.class);
    private final ActivityPostService activityPostService = org.mockito.Mockito.mock(ActivityPostService.class);

    private final CollectionService service = new CollectionService(
            collectionRepository,
            collectionItemRepository,
            userRepository,
            mediaRepository,
            mediaCatalogService,
            libraryEntryRepository,
            activityPostService
    );

    @Test
    void createCollectionSlugifiesName() {
        UUID userId = UUID.randomUUID();
        UUID collectionId = UUID.randomUUID();
        when(collectionRepository.existsByUserIdAndSlug(userId, "halloween-night")).thenReturn(false);
        when(collectionRepository.save(any(CollectionEntity.class))).thenAnswer(invocation -> {
            CollectionEntity entity = invocation.getArgument(0);
            ReflectionTestUtils.setField(entity, "id", collectionId);
            ReflectionTestUtils.setField(entity, "createdAt", OffsetDateTime.parse("2026-05-02T12:00:00Z"));
            ReflectionTestUtils.setField(entity, "updatedAt", OffsetDateTime.parse("2026-05-02T12:00:00Z"));
            return entity;
        });

        var response = service.createCollection(
                userId,
                new CreateCollectionRequest("Halloween Night!", "Spooky picks")
        );

        assertEquals(collectionId, response.id());
        assertEquals("Halloween Night!", response.name());
        assertEquals("halloween-night", response.slug());
        assertEquals("Spooky picks", response.description());
        assertTrue(response.ownedByViewer());
    }

    @Test
    void createCollectionRejectsDuplicateSlugForSameUser() {
        UUID userId = UUID.randomUUID();
        when(collectionRepository.existsByUserIdAndSlug(userId, "halloween-night")).thenReturn(true);

        ResponseStatusException error = assertThrows(
                ResponseStatusException.class,
                () -> service.createCollection(userId, new CreateCollectionRequest("Halloween Night", null))
        );

        assertEquals(HttpStatus.CONFLICT, error.getStatusCode());
    }

    @Test
    void publicListIncludesPreviewItemsAndCount() {
        UUID viewerId = UUID.randomUUID();
        UserEntity user = user("duckfan");
        UUID userId = user.getId();
        MediaEntity media = media(MediaKind.movie, 101, "The Quiet Hour", "/quiet.jpg");
        CollectionEntity collection = collection(userId, "Halloween", "halloween");
        CollectionItemEntity item = item(collection.getId(), media.getId(), 0);

        when(userRepository.findByUsernameIgnoreCase("duckfan")).thenReturn(Optional.of(user));
        when(collectionRepository.findByUserIdOrderByCreatedAtDesc(userId)).thenReturn(List.of(collection));
        when(collectionItemRepository.findByCollectionIdInOrderByCollectionIdAscPositionAscAddedAtAsc(
                List.of(collection.getId()))).thenReturn(List.of(item));
        when(mediaRepository.findAllById(List.of(media.getId()))).thenReturn(List.of(media));

        var response = service.listUserCollections("duckfan", viewerId);

        assertEquals(1, response.size());
        assertEquals(1, response.getFirst().itemCount());
        assertEquals("The Quiet Hour", response.getFirst().previewItems().getFirst().title());
        assertEquals("/quiet.jpg", response.getFirst().previewItems().getFirst().posterPath());
        assertEquals(false, response.getFirst().ownedByViewer());
    }

    @Test
    void publicDetailPreservesItemOrder() {
        UserEntity user = user("duckfan");
        UUID userId = user.getId();
        MediaEntity first = media(MediaKind.movie, 101, "First", "/first.jpg");
        MediaEntity second = media(MediaKind.tv, 202, "Second", "/second.jpg");
        CollectionEntity collection = collection(userId, "Halloween", "halloween");
        CollectionItemEntity secondItem = item(collection.getId(), second.getId(), 1);
        CollectionItemEntity firstItem = item(collection.getId(), first.getId(), 0);

        when(userRepository.findByUsernameIgnoreCase("duckfan")).thenReturn(Optional.of(user));
        when(collectionRepository.findByUserIdAndSlug(userId, "halloween")).thenReturn(Optional.of(collection));
        when(collectionItemRepository.findByCollectionIdOrderByPositionAscAddedAtAsc(collection.getId()))
                .thenReturn(List.of(firstItem, secondItem));
        when(mediaRepository.findAllById(List.of(first.getId(), second.getId()))).thenReturn(List.of(first, second));

        var response = service.getUserCollection("duckfan", "halloween", userId);

        assertEquals("First", response.items().get(0).title());
        assertEquals("Second", response.items().get(1).title());
        assertTrue(response.ownedByViewer());
    }

    @Test
    void addItemCreatesPlanningLibraryEntryWhenMissing() {
        UUID userId = UUID.randomUUID();
        UUID collectionId = UUID.randomUUID();
        MediaEntity media = media(MediaKind.movie, 101, "The Quiet Hour", "/quiet.jpg");
        CollectionEntity collection = collection(userId, "Halloween", "halloween");
        CollectionItemEntity savedItem = item(collectionId, media.getId(), 0);

        when(collectionRepository.findById(collectionId)).thenReturn(Optional.of(collection));
        when(mediaCatalogService.resolveOrCreate(MediaKind.movie, 101)).thenReturn(media);
        when(collectionItemRepository.findByCollectionIdAndMediaId(collectionId, media.getId()))
                .thenReturn(Optional.empty());
        when(collectionItemRepository.nextPosition(collectionId)).thenReturn(0);
        when(collectionItemRepository.save(any(CollectionItemEntity.class))).thenReturn(savedItem);
        when(libraryEntryRepository.findByUserIdAndMediaId(userId, media.getId())).thenReturn(Optional.empty());
        when(libraryEntryRepository.save(any(LibraryEntryEntity.class))).thenAnswer(invocation -> invocation.getArgument(0));

        service.addItem(userId, collectionId, new AddCollectionItemRequest("movie", 101));

        verify(libraryEntryRepository).save(any(LibraryEntryEntity.class));
        verify(activityPostService).postLibraryStatusChange(
                eq(userId),
                eq(media),
                any(LibraryEntryEntity.class),
                isNull(),
                eq(LibraryStatus.planning)
        );
    }

    @Test
    void addItemDoesNotDuplicateExistingCollectionItem() {
        UUID userId = UUID.randomUUID();
        UUID collectionId = UUID.randomUUID();
        MediaEntity media = media(MediaKind.movie, 101, "The Quiet Hour", "/quiet.jpg");
        CollectionEntity collection = collection(userId, "Halloween", "halloween");
        CollectionItemEntity existingItem = item(collectionId, media.getId(), 0);

        when(collectionRepository.findById(collectionId)).thenReturn(Optional.of(collection));
        when(mediaCatalogService.resolveOrCreate(MediaKind.movie, 101)).thenReturn(media);
        when(collectionItemRepository.findByCollectionIdAndMediaId(collectionId, media.getId()))
                .thenReturn(Optional.of(existingItem));
        when(libraryEntryRepository.findByUserIdAndMediaId(userId, media.getId()))
                .thenReturn(Optional.of(new LibraryEntryEntity(userId, media.getId(), LibraryStatus.planning)));

        var response = service.addItem(userId, collectionId, new AddCollectionItemRequest("movie", 101));

        assertEquals(existingItem.getId(), response.id());
        verify(collectionItemRepository, never()).save(any(CollectionItemEntity.class));
        verify(libraryEntryRepository, never()).save(any(LibraryEntryEntity.class));
        verify(activityPostService, never()).postLibraryStatusChange(
                any(), any(), any(), any(), any()
        );
    }

    @Test
    void removeItemLeavesLibraryEntryIntact() {
        UUID userId = UUID.randomUUID();
        UUID collectionId = UUID.randomUUID();
        UUID mediaId = UUID.randomUUID();
        CollectionEntity collection = collection(userId, "Halloween", "halloween");
        CollectionItemEntity existingItem = item(collectionId, mediaId, 0);

        when(collectionRepository.findById(collectionId)).thenReturn(Optional.of(collection));
        when(collectionItemRepository.findByIdAndCollectionId(existingItem.getId(), collectionId))
                .thenReturn(Optional.of(existingItem));

        service.removeItem(userId, collectionId, existingItem.getId());

        verify(collectionItemRepository).delete(existingItem);
        verify(libraryEntryRepository, never()).delete(any());
    }

    @Test
    void reorderRejectsMissingOrExtraItemIds() {
        UUID userId = UUID.randomUUID();
        UUID collectionId = UUID.randomUUID();
        CollectionEntity collection = collection(userId, "Halloween", "halloween");
        CollectionItemEntity existingItem = item(collectionId, UUID.randomUUID(), 0);

        when(collectionRepository.findById(collectionId)).thenReturn(Optional.of(collection));
        when(collectionItemRepository.findByCollectionIdOrderByPositionAscAddedAtAsc(collectionId))
                .thenReturn(List.of(existingItem));

        ResponseStatusException error = assertThrows(
                ResponseStatusException.class,
                () -> service.reorderItems(userId, collectionId, new ReorderCollectionItemsRequest(List.of()))
        );

        assertEquals(HttpStatus.BAD_REQUEST, error.getStatusCode());
    }

    private UserEntity user(String username) {
        UserEntity user = new UserEntity(username + "@example.com", username, "", null, null);
        ReflectionTestUtils.setField(user, "id", UUID.randomUUID());
        ReflectionTestUtils.setField(user, "createdAt", OffsetDateTime.parse("2026-04-01T00:00:00Z"));
        return user;
    }

    private CollectionEntity collection(UUID userId, String name, String slug) {
        CollectionEntity collection = new CollectionEntity(userId, name, slug, null);
        ReflectionTestUtils.setField(collection, "id", UUID.randomUUID());
        ReflectionTestUtils.setField(collection, "createdAt", OffsetDateTime.parse("2026-05-02T12:00:00Z"));
        ReflectionTestUtils.setField(collection, "updatedAt", OffsetDateTime.parse("2026-05-02T12:00:00Z"));
        return collection;
    }

    private MediaEntity media(MediaKind kind, long tmdbId, String title, String posterPath) {
        MediaEntity media = new MediaEntity(kind, tmdbId, title);
        ReflectionTestUtils.setField(media, "id", UUID.randomUUID());
        media.setPosterPath(posterPath);
        media.setBackdropPath("/backdrop.jpg");
        media.setReleaseYear(2026);
        return media;
    }

    private CollectionItemEntity item(UUID collectionId, UUID mediaId, int position) {
        CollectionItemEntity item = new CollectionItemEntity(collectionId, mediaId, position);
        ReflectionTestUtils.setField(item, "id", UUID.randomUUID());
        ReflectionTestUtils.setField(item, "addedAt", OffsetDateTime.parse("2026-05-02T12:00:00Z"));
        return item;
    }
}
