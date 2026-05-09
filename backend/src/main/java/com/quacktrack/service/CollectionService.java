package com.quacktrack.service;

import com.quacktrack.dto.request.AddCollectionItemRequest;
import com.quacktrack.dto.request.CreateCollectionRequest;
import com.quacktrack.dto.request.ReorderCollectionItemsRequest;
import com.quacktrack.dto.request.UpdateCollectionRequest;
import com.quacktrack.dto.response.CollectionDetailResponse;
import com.quacktrack.dto.response.CollectionItemResponse;
import com.quacktrack.dto.response.CollectionMediaResponse;
import com.quacktrack.dto.response.CollectionSummaryResponse;
import com.quacktrack.dto.response.UserSummaryResponse;
import com.quacktrack.entity.CollectionEntity;
import com.quacktrack.entity.CollectionItemEntity;
import com.quacktrack.entity.LibraryEntryEntity;
import com.quacktrack.entity.MediaEntity;
import com.quacktrack.entity.UserEntity;
import com.quacktrack.entity.enums.LibraryStatus;
import com.quacktrack.entity.enums.MediaKind;
import com.quacktrack.entity.enums.MediaVariant;
import com.quacktrack.repository.CollectionItemRepository;
import com.quacktrack.repository.CollectionRepository;
import com.quacktrack.repository.LibraryEntryRepository;
import com.quacktrack.repository.MediaRepository;
import com.quacktrack.repository.UserRepository;
import java.text.Normalizer;
import java.time.OffsetDateTime;
import java.util.ArrayList;
import java.util.HashMap;
import java.util.HashSet;
import java.util.LinkedHashMap;
import java.util.List;
import java.util.Map;
import java.util.Optional;
import java.util.Set;
import java.util.UUID;
import java.util.regex.Pattern;
import java.util.stream.Collectors;
import org.springframework.http.HttpStatus;
import org.springframework.stereotype.Service;
import org.springframework.transaction.annotation.Transactional;
import org.springframework.web.server.ResponseStatusException;

@Service
public class CollectionService {

    private static final int NAME_MAX_LENGTH = 80;
    private static final int DESCRIPTION_MAX_LENGTH = 500;
    private static final int PREVIEW_LIMIT = 3;
    private static final Pattern NON_ASCII_MARK = Pattern.compile("\\p{M}+");

    private final CollectionRepository collectionRepository;
    private final CollectionItemRepository collectionItemRepository;
    private final UserRepository userRepository;
    private final MediaRepository mediaRepository;
    private final MediaCatalogService mediaCatalogService;
    private final LibraryEntryRepository libraryEntryRepository;
    private final ActivityPostService activityPostService;

    public CollectionService(
            CollectionRepository collectionRepository,
            CollectionItemRepository collectionItemRepository,
            UserRepository userRepository,
            MediaRepository mediaRepository,
            MediaCatalogService mediaCatalogService,
            LibraryEntryRepository libraryEntryRepository,
            ActivityPostService activityPostService
    ) {
        this.collectionRepository = collectionRepository;
        this.collectionItemRepository = collectionItemRepository;
        this.userRepository = userRepository;
        this.mediaRepository = mediaRepository;
        this.mediaCatalogService = mediaCatalogService;
        this.libraryEntryRepository = libraryEntryRepository;
        this.activityPostService = activityPostService;
    }

    @Transactional(readOnly = true)
    public List<CollectionSummaryResponse> listUserCollections(String username, UUID viewerId) {
        UserEntity user = requireUser(username);
        List<CollectionEntity> collections = collectionRepository.findByUserIdOrderByCreatedAtDesc(user.getId());
        return toSummaries(collections, viewerId, null);
    }

    @Transactional(readOnly = true)
    public CollectionDetailResponse getUserCollection(String username, String slug, UUID viewerId) {
        UserEntity user = requireUser(username);
        CollectionEntity collection = collectionRepository.findByUserIdAndSlug(user.getId(), slug)
                .orElseThrow(() -> new ResponseStatusException(HttpStatus.NOT_FOUND, "Collection not found"));
        List<CollectionItemEntity> items = collectionItemRepository
                .findByCollectionIdOrderByPositionAscAddedAtAsc(collection.getId());
        return toDetail(collection, user, items, mediaById(items), viewerId);
    }

    @Transactional(readOnly = true)
    public List<CollectionSummaryResponse> listCurrentUserCollections(
            UUID userId,
            String mediaType,
            Long tmdbId
    ) {
        return listCurrentUserCollections(userId, mediaType, tmdbId, MediaVariant.main.name());
    }

    @Transactional(readOnly = true)
    public List<CollectionSummaryResponse> listCurrentUserCollections(
            UUID userId,
            String mediaType,
            Long tmdbId,
            String rawVariant
    ) {
        UUID requestedMediaId = requestedMediaId(mediaType, tmdbId, rawVariant).orElse(null);
        return toSummaries(collectionRepository.findByUserIdOrderByCreatedAtDesc(userId), userId, requestedMediaId);
    }

    @Transactional
    public CollectionSummaryResponse createCollection(UUID userId, CreateCollectionRequest request) {
        String name = cleanName(request.name());
        String description = cleanDescription(request.description());
        String slug = slugify(name);
        if (collectionRepository.existsByUserIdAndSlug(userId, slug)) {
            throw new ResponseStatusException(HttpStatus.CONFLICT, "Collection name already exists");
        }
        CollectionEntity saved = collectionRepository.save(new CollectionEntity(userId, name, slug, description));
        return toSummary(saved, List.of(), Map.of(), userId, null);
    }

    @Transactional
    public CollectionSummaryResponse updateCollection(UUID userId, UUID collectionId, UpdateCollectionRequest request) {
        CollectionEntity collection = requireOwnedCollection(userId, collectionId);
        String name = cleanName(request.name());
        String description = cleanDescription(request.description());
        String slug = slugify(name);
        collectionRepository.findByUserIdAndSlug(userId, slug)
                .filter(other -> !other.getId().equals(collectionId))
                .ifPresent(other -> {
                    throw new ResponseStatusException(HttpStatus.CONFLICT, "Collection name already exists");
                });
        collection.update(name, slug, description);
        CollectionEntity saved = collectionRepository.save(collection);
        List<CollectionItemEntity> items = collectionItemRepository.findByCollectionIdOrderByPositionAscAddedAtAsc(collectionId);
        return toSummary(saved, items, mediaById(items), userId, null);
    }

    @Transactional
    public void deleteCollection(UUID userId, UUID collectionId) {
        CollectionEntity collection = requireOwnedCollection(userId, collectionId);
        collectionRepository.delete(collection);
    }

    @Transactional
    public CollectionItemResponse addItem(UUID userId, UUID collectionId, AddCollectionItemRequest request) {
        CollectionEntity collection = requireOwnedCollection(userId, collectionId);
        MediaKind mediaKind = parseMediaKind(request.mediaType());
        MediaVariant mediaVariant = parseMediaVariant(request.mediaVariant());
        if (request.tmdbId() <= 0) {
            throw new ResponseStatusException(HttpStatus.BAD_REQUEST, "tmdbId is required");
        }
        MediaEntity media = resolveOrCreate(mediaKind, request.tmdbId(), mediaVariant);
        ensurePlanningLibraryEntry(userId, media);

        CollectionItemEntity item = collectionItemRepository
                .findByCollectionIdAndMediaId(collectionId, media.getId())
                .orElseGet(() -> {
                    int position = collectionItemRepository.nextPosition(collectionId);
                    CollectionItemEntity saved = collectionItemRepository.save(
                            new CollectionItemEntity(collectionId, media.getId(), position));
                    collection.touch();
                    collectionRepository.save(collection);
                    return saved;
                });
        return toItemResponse(item, media);
    }

    @Transactional
    public void removeItem(UUID userId, UUID collectionId, UUID itemId) {
        CollectionEntity collection = requireOwnedCollection(userId, collectionId);
        CollectionItemEntity item = collectionItemRepository.findByIdAndCollectionId(itemId, collectionId)
                .orElseThrow(() -> new ResponseStatusException(HttpStatus.NOT_FOUND, "Collection item not found"));
        collectionItemRepository.delete(item);
        collection.touch();
        collectionRepository.save(collection);
    }

    @Transactional
    public CollectionDetailResponse reorderItems(UUID userId, UUID collectionId, ReorderCollectionItemsRequest request) {
        CollectionEntity collection = requireOwnedCollection(userId, collectionId);
        List<CollectionItemEntity> items = collectionItemRepository.findByCollectionIdOrderByPositionAscAddedAtAsc(collectionId);
        List<UUID> requested = request.itemIds() == null ? List.of() : request.itemIds();
        Set<UUID> existingIds = items.stream().map(CollectionItemEntity::getId).collect(Collectors.toSet());
        Set<UUID> requestedIds = new HashSet<>(requested);
        if (requested.size() != items.size() || requestedIds.size() != requested.size() || !requestedIds.equals(existingIds)) {
            throw new ResponseStatusException(HttpStatus.BAD_REQUEST, "itemIds must match the collection items");
        }

        Map<UUID, CollectionItemEntity> itemById = items.stream()
                .collect(Collectors.toMap(CollectionItemEntity::getId, item -> item));
        List<CollectionItemEntity> ordered = new ArrayList<>();
        for (int i = 0; i < requested.size(); i++) {
            CollectionItemEntity item = itemById.get(requested.get(i));
            item.setPosition(i);
            ordered.add(item);
        }
        collectionItemRepository.saveAll(ordered);
        collection.touch();
        collectionRepository.save(collection);
        UserEntity owner = userRepository.findById(userId)
                .orElseThrow(() -> new ResponseStatusException(HttpStatus.NOT_FOUND, "User not found"));
        return toDetail(collection, owner, ordered, mediaById(ordered), userId);
    }

    private void ensurePlanningLibraryEntry(UUID userId, MediaEntity media) {
        if (libraryEntryRepository.findByUserIdAndMediaId(userId, media.getId()).isPresent()) {
            return;
        }
        LibraryEntryEntity entry = new LibraryEntryEntity(userId, media.getId(), LibraryStatus.planning);
        entry.setLastInteractedAt(OffsetDateTime.now());
        LibraryEntryEntity saved = libraryEntryRepository.save(entry);
        activityPostService.postLibraryStatusChange(userId, media, saved, null, LibraryStatus.planning);
    }

    private List<CollectionSummaryResponse> toSummaries(
            List<CollectionEntity> collections,
            UUID viewerId,
            UUID requestedMediaId
    ) {
        if (collections.isEmpty()) {
            return List.of();
        }
        List<UUID> collectionIds = collections.stream().map(CollectionEntity::getId).toList();
        List<CollectionItemEntity> allItems = collectionItemRepository
                .findByCollectionIdInOrderByCollectionIdAscPositionAscAddedAtAsc(collectionIds);
        Map<UUID, List<CollectionItemEntity>> itemsByCollection = new LinkedHashMap<>();
        for (CollectionItemEntity item : allItems) {
            itemsByCollection.computeIfAbsent(item.getCollectionId(), key -> new ArrayList<>()).add(item);
        }
        Map<UUID, MediaEntity> mediaById = mediaById(allItems);
        return collections.stream()
                .map(collection -> toSummary(
                        collection,
                        itemsByCollection.getOrDefault(collection.getId(), List.of()),
                        mediaById,
                        viewerId,
                        requestedMediaId
                ))
                .toList();
    }

    private CollectionSummaryResponse toSummary(
            CollectionEntity collection,
            List<CollectionItemEntity> items,
            Map<UUID, MediaEntity> mediaById,
            UUID viewerId,
            UUID requestedMediaId
    ) {
        List<CollectionMediaResponse> previews = items.stream()
                .limit(PREVIEW_LIMIT)
                .map(item -> mediaById.get(item.getMediaId()))
                .filter(media -> media != null)
                .map(this::toMediaResponse)
                .toList();
        boolean containsRequested = requestedMediaId != null
                && items.stream().anyMatch(item -> requestedMediaId.equals(item.getMediaId()));
        return new CollectionSummaryResponse(
                collection.getId(),
                collection.getName(),
                collection.getSlug(),
                collection.getDescription(),
                items.size(),
                previews,
                collection.getCreatedAt() == null ? null : collection.getCreatedAt().toString(),
                collection.getUpdatedAt() == null ? null : collection.getUpdatedAt().toString(),
                viewerId != null && viewerId.equals(collection.getUserId()),
                containsRequested,
                collection.getVisibility()
        );
    }

    private CollectionDetailResponse toDetail(
            CollectionEntity collection,
            UserEntity owner,
            List<CollectionItemEntity> items,
            Map<UUID, MediaEntity> mediaById,
            UUID viewerId
    ) {
        return new CollectionDetailResponse(
                collection.getId(),
                new UserSummaryResponse(owner.getId(), owner.getUsername(), owner.getAvatarUrl(), owner.getRole()),
                collection.getName(),
                collection.getSlug(),
                collection.getDescription(),
                items.size(),
                items.stream()
                        .map(item -> toItemResponse(item, mediaById.get(item.getMediaId())))
                        .filter(item -> item != null)
                        .toList(),
                collection.getCreatedAt() == null ? null : collection.getCreatedAt().toString(),
                collection.getUpdatedAt() == null ? null : collection.getUpdatedAt().toString(),
                viewerId != null && viewerId.equals(collection.getUserId()),
                collection.getVisibility()
        );
    }

    private CollectionItemResponse toItemResponse(CollectionItemEntity item, MediaEntity media) {
        if (media == null) {
            return null;
        }
        return new CollectionItemResponse(
                item.getId(),
                media.getMediaType().name(),
                media.getTmdbId(),
                media.getTitle(),
                media.getReleaseYear(),
                media.getPosterPath(),
                media.getBackdropPath(),
                item.getPosition(),
                item.getAddedAt() == null ? null : item.getAddedAt().toString(),
                media.getMediaVariant().name(),
                parentTitle(media)
        );
    }

    private CollectionMediaResponse toMediaResponse(MediaEntity media) {
        return new CollectionMediaResponse(
                media.getMediaType().name(),
                media.getTmdbId(),
                media.getTitle(),
                media.getReleaseYear(),
                media.getPosterPath(),
                media.getBackdropPath(),
                media.getMediaVariant().name(),
                parentTitle(media)
        );
    }

    private Map<UUID, MediaEntity> mediaById(List<CollectionItemEntity> items) {
        List<UUID> mediaIds = items.stream().map(CollectionItemEntity::getMediaId).distinct().toList();
        if (mediaIds.isEmpty()) {
            return Map.of();
        }
        Map<UUID, MediaEntity> mediaById = new HashMap<>();
        for (MediaEntity media : mediaRepository.findAllById(mediaIds)) {
            mediaById.put(media.getId(), media);
        }
        return mediaById;
    }

    private Optional<UUID> requestedMediaId(String mediaType, Long tmdbId, String rawVariant) {
        if (mediaType == null || mediaType.isBlank() || tmdbId == null) {
            return Optional.empty();
        }
        MediaKind mediaKind = parseMediaKind(mediaType);
        MediaVariant mediaVariant = parseMediaVariant(rawVariant);
        Optional<MediaEntity> media = mediaVariant == MediaVariant.main
                ? mediaRepository.findByMediaTypeAndTmdbId(mediaKind, tmdbId)
                : mediaRepository.findByMediaTypeAndTmdbIdAndMediaVariant(mediaKind, tmdbId, mediaVariant);
        return media
                .map(MediaEntity::getId);
    }

    private MediaEntity resolveOrCreate(MediaKind kind, long tmdbId, MediaVariant variant) {
        if (variant == MediaVariant.main) {
            return mediaCatalogService.resolveOrCreate(kind, tmdbId);
        }
        return mediaCatalogService.resolveOrCreate(kind, tmdbId, variant);
    }

    private CollectionEntity requireOwnedCollection(UUID userId, UUID collectionId) {
        CollectionEntity collection = collectionRepository.findById(collectionId)
                .orElseThrow(() -> new ResponseStatusException(HttpStatus.NOT_FOUND, "Collection not found"));
        if (!collection.getUserId().equals(userId)) {
            throw new ResponseStatusException(HttpStatus.FORBIDDEN, "Collection not found");
        }
        return collection;
    }

    private UserEntity requireUser(String username) {
        UserEntity user = userRepository.findByUsernameIgnoreCase(username)
                .orElseThrow(() -> new ResponseStatusException(HttpStatus.NOT_FOUND, "User not found"));
        if (!user.isActive()) {
            throw new ResponseStatusException(HttpStatus.NOT_FOUND, "User not found");
        }
        return user;
    }

    private MediaKind parseMediaKind(String raw) {
        if (raw == null || raw.isBlank()) {
            throw new ResponseStatusException(HttpStatus.BAD_REQUEST, "mediaType is required");
        }
        try {
            return MediaKind.fromString(raw);
        } catch (IllegalArgumentException ex) {
            throw new ResponseStatusException(HttpStatus.BAD_REQUEST, "Unsupported mediaType: " + raw);
        }
    }

    private MediaVariant parseMediaVariant(String raw) {
        try {
            return MediaVariant.fromString(raw);
        } catch (IllegalArgumentException ex) {
            throw new ResponseStatusException(HttpStatus.BAD_REQUEST, "Unsupported mediaVariant: " + raw);
        }
    }

    private String parentTitle(MediaEntity media) {
        if (media == null || media.getMediaVariant() != MediaVariant.specials || media.getTitle() == null) {
            return null;
        }
        String suffix = ": Specials";
        return media.getTitle().endsWith(suffix)
                ? media.getTitle().substring(0, media.getTitle().length() - suffix.length())
                : null;
    }

    private String cleanName(String raw) {
        String name = raw == null ? "" : raw.strip();
        if (name.isEmpty()) {
            throw new ResponseStatusException(HttpStatus.BAD_REQUEST, "name is required");
        }
        if (name.length() > NAME_MAX_LENGTH) {
            throw new ResponseStatusException(HttpStatus.BAD_REQUEST, "name must be 80 characters or less");
        }
        return name;
    }

    private String cleanDescription(String raw) {
        if (raw == null) {
            return null;
        }
        String description = raw.strip();
        if (description.isEmpty()) {
            return null;
        }
        if (description.length() > DESCRIPTION_MAX_LENGTH) {
            throw new ResponseStatusException(HttpStatus.BAD_REQUEST, "description must be 500 characters or less");
        }
        return description;
    }

    private String slugify(String value) {
        String normalized = Normalizer.normalize(value, Normalizer.Form.NFD);
        String withoutMarks = NON_ASCII_MARK.matcher(normalized).replaceAll("");
        String slug = withoutMarks
                .toLowerCase(java.util.Locale.ROOT)
                .replaceAll("[^a-z0-9]+", "-")
                .replaceAll("(^-+|-+$)", "");
        if (slug.isBlank()) {
            throw new ResponseStatusException(HttpStatus.BAD_REQUEST, "name must include letters or numbers");
        }
        return slug;
    }
}
