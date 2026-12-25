package collections

import (
	"cmp"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"strings"
	"time"
	"unicode"
	"uuid"

	"golang.org/x/text/unicode/norm"

	"quacktrack/backend/internal/catalog"
	"quacktrack/backend/internal/timefmt"
)

const previewLimit = 3
const nameMaxLength = 80
const descriptionMaxLength = 500

type Store interface {
	FindCollectionUserByID(context.Context, string) (User, bool, error)
	FindCollectionUserByUsername(context.Context, string) (User, bool, error)
	ListCollectionsByUser(context.Context, string) ([]Collection, error)
	FindCollectionByUserAndSlug(context.Context, string, string) (Collection, bool, error)
	FindCollectionByID(context.Context, string) (Collection, bool, error)
	PersistCollection(context.Context, Collection) (Collection, error)
	DeleteCollection(context.Context, string) error
	ListCollectionItemsByCollectionIDs(context.Context, []string) ([]CollectionItem, error)
	FindCollectionItemByCollectionAndMedia(context.Context, string, string) (CollectionItem, bool, error)
	FindCollectionItemByIDAndCollection(context.Context, string, string) (CollectionItem, bool, error)
	NextCollectionItemPosition(context.Context, string) (int, error)
	PersistCollectionItem(context.Context, CollectionItem) (CollectionItem, error)
	PersistCollectionItems(context.Context, []CollectionItem) error
	DeleteCollectionItem(context.Context, string) error
	ListCollectionMediaByIDs(context.Context, []string) ([]Media, error)
	FindCollectionMedia(context.Context, string, int64, string) (Media, bool, error)
	PersistCollectionMedia(context.Context, Media) (Media, error)
	LibraryEntryExists(context.Context, string, string) (bool, error)
	PersistPlanningLibraryEntry(context.Context, string, string) (string, error)
	CreateCollectionActivity(context.Context, CollectionActivity) error
}

type Catalog interface {
	MediaMetadata(context.Context, string, int) (catalog.MediaDetail, error)
	SpecialsDetail(context.Context, int) (catalog.MediaDetail, error)
}

type Service struct {
	store   Store
	catalog Catalog
}

func NewService(store Store, catalog Catalog) *Service {
	return &Service{store: store, catalog: catalog}
}

func (s *Service) ListUserCollections(ctx context.Context, username string, viewerID *string) ([]CollectionSummaryResponse, error) {
	user, err := s.requireUser(ctx, username)
	if err != nil {
		return nil, err
	}
	return s.summarizeCollections(ctx, user.ID, viewerID, nil)
}

func (s *Service) GetUserCollection(ctx context.Context, username string, slug string, viewerID *string) (CollectionDetailResponse, error) {
	user, err := s.requireUser(ctx, username)
	if err != nil {
		return CollectionDetailResponse{}, err
	}
	collection, ok, err := s.store.FindCollectionByUserAndSlug(ctx, user.ID, strings.TrimSpace(slug))
	if err != nil {
		return CollectionDetailResponse{}, err
	}
	if !ok {
		return CollectionDetailResponse{}, NewHTTPError(http.StatusNotFound, "Collection not found")
	}
	items, err := s.store.ListCollectionItemsByCollectionIDs(ctx, []string{collection.ID})
	if err != nil {
		return CollectionDetailResponse{}, err
	}
	mediaByID, err := s.mediaByID(ctx, items)
	if err != nil {
		return CollectionDetailResponse{}, err
	}
	return toDetail(collection, user, items, mediaByID, viewerID), nil
}

func (s *Service) ListCurrentUserCollections(ctx context.Context, userID string, mediaType string, tmdbID *int64, variant string) ([]CollectionSummaryResponse, error) {
	var requestedMediaID *string
	if strings.TrimSpace(mediaType) != "" && tmdbID != nil {
		normalizedType, normalizedVariant, err := normalizeMedia(mediaType, variant)
		if err != nil {
			return nil, err
		}
		media, ok, err := s.store.FindCollectionMedia(ctx, normalizedType, *tmdbID, normalizedVariant)
		if err != nil {
			return nil, err
		}
		if ok {
			requestedMediaID = &media.ID
		}
	}
	return s.summarizeCollections(ctx, userID, &userID, requestedMediaID)
}

func (s *Service) summarizeCollections(ctx context.Context, ownerID string, viewerID *string, requestedMediaID *string) ([]CollectionSummaryResponse, error) {
	collections, err := s.store.ListCollectionsByUser(ctx, ownerID)
	if err != nil {
		return nil, err
	}
	if len(collections) == 0 {
		return []CollectionSummaryResponse{}, nil
	}
	collectionIDs := make([]string, 0, len(collections))
	for _, collection := range collections {
		collectionIDs = append(collectionIDs, collection.ID)
	}
	items, err := s.store.ListCollectionItemsByCollectionIDs(ctx, collectionIDs)
	if err != nil {
		return nil, err
	}
	itemsByCollection := map[string][]CollectionItem{}
	previewItems := make([]CollectionItem, 0, len(collections)*previewLimit)
	for _, item := range items {
		list := append(itemsByCollection[item.CollectionID], item)
		itemsByCollection[item.CollectionID] = list
		if len(list) <= previewLimit {
			previewItems = append(previewItems, item)
		}
	}
	mediaByID, err := s.mediaByID(ctx, previewItems)
	if err != nil {
		return nil, err
	}
	responses := make([]CollectionSummaryResponse, 0, len(collections))
	for _, collection := range collections {
		responses = append(responses, toSummary(collection, itemsByCollection[collection.ID], mediaByID, viewerID, requestedMediaID))
	}
	return responses, nil
}

func (s *Service) CreateCollection(ctx context.Context, userID string, request CreateCollectionRequest) (CollectionSummaryResponse, error) {
	name, err := cleanName(request.Name)
	if err != nil {
		return CollectionSummaryResponse{}, err
	}
	description, err := cleanDescription(request.Description)
	if err != nil {
		return CollectionSummaryResponse{}, err
	}
	slug, err := slugify(name)
	if err != nil {
		return CollectionSummaryResponse{}, err
	}
	_, exists, err := s.store.FindCollectionByUserAndSlug(ctx, userID, slug)
	if err != nil {
		return CollectionSummaryResponse{}, err
	}
	if exists {
		return CollectionSummaryResponse{}, NewHTTPError(http.StatusConflict, "Collection name already exists")
	}
	now := time.Now().UTC()
	collection, err := s.store.PersistCollection(ctx, Collection{
		ID:          uuid.NewV4().String(),
		UserID:      userID,
		Name:        name,
		Slug:        slug,
		Description: description,
		Visibility:  "public",
		CreatedAt:   now,
		UpdatedAt:   now,
	})
	if err != nil {
		return CollectionSummaryResponse{}, err
	}
	return toSummary(collection, nil, map[string]Media{}, &userID, nil), nil
}

func (s *Service) UpdateCollection(ctx context.Context, userID string, collectionID string, request UpdateCollectionRequest) (CollectionSummaryResponse, error) {
	collection, err := s.requireOwnedCollection(ctx, userID, collectionID)
	if err != nil {
		return CollectionSummaryResponse{}, err
	}
	name, err := cleanName(request.Name)
	if err != nil {
		return CollectionSummaryResponse{}, err
	}
	description, err := cleanDescription(request.Description)
	if err != nil {
		return CollectionSummaryResponse{}, err
	}
	slug := collection.Slug
	if name != collection.Name {
		slug, err = slugify(name)
		if err != nil {
			return CollectionSummaryResponse{}, err
		}
	}
	if slug != collection.Slug {
		_, exists, err := s.store.FindCollectionByUserAndSlug(ctx, userID, slug)
		if err != nil {
			return CollectionSummaryResponse{}, err
		}
		if exists {
			return CollectionSummaryResponse{}, NewHTTPError(http.StatusConflict, "Collection name already exists")
		}
	}
	collection.Name = name
	collection.Slug = slug
	collection.Description = description
	collection.UpdatedAt = time.Now().UTC()
	updated, err := s.store.PersistCollection(ctx, collection)
	if err != nil {
		return CollectionSummaryResponse{}, err
	}
	items, err := s.store.ListCollectionItemsByCollectionIDs(ctx, []string{collectionID})
	if err != nil {
		return CollectionSummaryResponse{}, err
	}
	mediaByID, err := s.mediaByID(ctx, items[:min(len(items), previewLimit)])
	if err != nil {
		return CollectionSummaryResponse{}, err
	}
	return toSummary(updated, items, mediaByID, &userID, nil), nil
}

func (s *Service) DeleteCollection(ctx context.Context, userID string, collectionID string) error {
	if _, err := s.requireOwnedCollection(ctx, userID, collectionID); err != nil {
		return err
	}
	return s.store.DeleteCollection(ctx, collectionID)
}

func (s *Service) AddItem(ctx context.Context, userID string, collectionID string, request AddCollectionItemRequest) (CollectionItemResponse, error) {
	if _, err := s.requireOwnedCollection(ctx, userID, collectionID); err != nil {
		return CollectionItemResponse{}, err
	}
	mediaType, variant, err := normalizeMedia(request.MediaType, request.MediaVariant)
	if err != nil {
		return CollectionItemResponse{}, err
	}
	if request.TMDBID <= 0 {
		return CollectionItemResponse{}, NewHTTPError(http.StatusBadRequest, "tmdbId is required")
	}
	media, err := s.resolveOrCreateMedia(ctx, mediaType, request.TMDBID, variant)
	if err != nil {
		return CollectionItemResponse{}, err
	}
	if err := s.ensurePlanningLibraryEntry(ctx, userID, media); err != nil {
		return CollectionItemResponse{}, err
	}
	if item, ok, err := s.store.FindCollectionItemByCollectionAndMedia(ctx, collectionID, media.ID); err != nil || ok {
		if err != nil {
			return CollectionItemResponse{}, err
		}
		return toItemResponse(item, media), nil
	}
	position, err := s.store.NextCollectionItemPosition(ctx, collectionID)
	if err != nil {
		return CollectionItemResponse{}, err
	}
	now := time.Now().UTC()
	item, err := s.store.PersistCollectionItem(ctx, CollectionItem{
		ID:           uuid.NewV4().String(),
		CollectionID: collectionID,
		MediaID:      media.ID,
		Position:     position,
		AddedAt:      now,
	})
	if err != nil {
		return CollectionItemResponse{}, err
	}
	return toItemResponse(item, media), nil
}

func (s *Service) RemoveItem(ctx context.Context, userID string, collectionID string, itemID string) error {
	if _, err := s.requireOwnedCollection(ctx, userID, collectionID); err != nil {
		return err
	}
	if _, ok, err := s.store.FindCollectionItemByIDAndCollection(ctx, itemID, collectionID); err != nil || !ok {
		if err != nil {
			return err
		}
		return NewHTTPError(http.StatusNotFound, "Collection item not found")
	}
	return s.store.DeleteCollectionItem(ctx, itemID)
}

func (s *Service) ReorderItems(ctx context.Context, userID string, collectionID string, request ReorderCollectionItemsRequest) (CollectionDetailResponse, error) {
	collection, err := s.requireOwnedCollection(ctx, userID, collectionID)
	if err != nil {
		return CollectionDetailResponse{}, err
	}
	items, err := s.store.ListCollectionItemsByCollectionIDs(ctx, []string{collectionID})
	if err != nil {
		return CollectionDetailResponse{}, err
	}
	if len(request.ItemIDs) != len(items) {
		return CollectionDetailResponse{}, NewHTTPError(http.StatusBadRequest, "itemIds must match the collection items")
	}
	itemByID := map[string]CollectionItem{}
	for _, item := range items {
		itemByID[item.ID] = item
	}
	seen := map[string]bool{}
	ordered := make([]CollectionItem, 0, len(request.ItemIDs))
	for position, itemID := range request.ItemIDs {
		item, ok := itemByID[itemID]
		if !ok || seen[itemID] {
			return CollectionDetailResponse{}, NewHTTPError(http.StatusBadRequest, "itemIds must match the collection items")
		}
		seen[itemID] = true
		item.Position = position
		ordered = append(ordered, item)
	}
	if err := s.store.PersistCollectionItems(ctx, ordered); err != nil {
		return CollectionDetailResponse{}, err
	}
	owner, ok, err := s.store.FindCollectionUserByID(ctx, userID)
	if err != nil {
		return CollectionDetailResponse{}, err
	}
	if !ok {
		return CollectionDetailResponse{}, NewHTTPError(http.StatusNotFound, "User not found")
	}
	mediaByID, err := s.mediaByID(ctx, ordered)
	if err != nil {
		return CollectionDetailResponse{}, err
	}
	return toDetail(collection, owner, ordered, mediaByID, &userID), nil
}

func (s *Service) requireUser(ctx context.Context, username string) (User, error) {
	user, ok, err := s.store.FindCollectionUserByUsername(ctx, strings.TrimSpace(username))
	if err != nil {
		return User{}, err
	}
	if !ok || !user.IsActive {
		return User{}, NewHTTPError(http.StatusNotFound, "User not found")
	}
	return user, nil
}

func (s *Service) requireOwnedCollection(ctx context.Context, userID string, collectionID string) (Collection, error) {
	collection, ok, err := s.store.FindCollectionByID(ctx, collectionID)
	if err != nil {
		return Collection{}, err
	}
	if !ok {
		return Collection{}, NewHTTPError(http.StatusNotFound, "Collection not found")
	}
	if collection.UserID != userID {
		return Collection{}, NewHTTPError(http.StatusForbidden, "Collection not found")
	}
	return collection, nil
}

func (s *Service) resolveOrCreateMedia(ctx context.Context, mediaType string, tmdbID int64, variant string) (Media, error) {
	if media, ok, err := s.store.FindCollectionMedia(ctx, mediaType, tmdbID, variant); err != nil || ok {
		return media, err
	}
	var parent *Media
	var detail catalog.MediaDetail
	var err error
	if variant == "specials" {
		parentMedia, parentErr := s.resolveOrCreateMedia(ctx, mediaType, tmdbID, "main")
		if parentErr != nil {
			return Media{}, parentErr
		}
		parent = &parentMedia
		detail, err = s.catalog.SpecialsDetail(ctx, int(tmdbID))
	} else {
		detail, err = s.catalog.MediaMetadata(ctx, mediaType, int(tmdbID))
	}
	if err != nil {
		return Media{}, err
	}
	media := Media{
		ID:             uuid.NewV4().String(),
		MediaType:      mediaType,
		TMDBID:         tmdbID,
		Title:          cmp.Or(detail.Title, "Untitled"),
		ReleaseYear:    detail.ReleaseYear,
		PosterPath:     detail.PosterPath,
		BackdropPath:   detail.BackdropPath,
		Variant:        variant,
		ReleaseDate:    detail.ReleaseDate,
		Rating10:       detail.Rating10,
		VoteCount:      detail.VoteCount,
		RuntimeMinutes: detail.Runtime,
		IsAdult:        detail.Adult,
		Genres:         detail.Genres,
	}
	if parent != nil {
		media.ParentMediaID = &parent.ID
		seasonNumber := 0
		media.VariantSeasonNumber = &seasonNumber
	}
	return s.store.PersistCollectionMedia(ctx, media)
}

func (s *Service) ensurePlanningLibraryEntry(ctx context.Context, userID string, media Media) error {
	exists, err := s.store.LibraryEntryExists(ctx, userID, media.ID)
	if err != nil {
		return err
	}
	if exists {
		return nil
	}
	entryID, err := s.store.PersistPlanningLibraryEntry(ctx, userID, media.ID)
	if err != nil {
		return err
	}
	return s.store.CreateCollectionActivity(ctx, CollectionActivity{
		ActorID:        userID,
		ActivityType:   "status_changed",
		MediaID:        media.ID,
		LibraryEntryID: entryID,
		Body:           "Plans to watch " + media.Title,
		Metadata:       `{"status":"planning","previousStatus":null}`,
	})
}

func (s *Service) mediaByID(ctx context.Context, items []CollectionItem) (map[string]Media, error) {
	seen := map[string]bool{}
	ids := make([]string, 0, len(items))
	for _, item := range items {
		if item.MediaID == "" || seen[item.MediaID] {
			continue
		}
		seen[item.MediaID] = true
		ids = append(ids, item.MediaID)
	}
	mediaByID := map[string]Media{}
	if len(ids) == 0 {
		return mediaByID, nil
	}
	mediaItems, err := s.store.ListCollectionMediaByIDs(ctx, ids)
	if err != nil {
		return nil, err
	}
	for _, media := range mediaItems {
		mediaByID[media.ID] = media
	}
	return mediaByID, nil
}

func toSummary(collection Collection, items []CollectionItem, mediaByID map[string]Media, viewerID *string, requestedMediaID *string) CollectionSummaryResponse {
	previews := make([]CollectionMediaResponse, 0, min(len(items), previewLimit))
	containsRequested := false
	for _, item := range items {
		if requestedMediaID != nil && item.MediaID == *requestedMediaID {
			containsRequested = true
		}
		if len(previews) >= previewLimit {
			continue
		}
		media, ok := mediaByID[item.MediaID]
		if !ok {
			continue
		}
		previews = append(previews, toMediaResponse(media))
	}
	return CollectionSummaryResponse{
		ID:                     collection.ID,
		Name:                   collection.Name,
		Slug:                   collection.Slug,
		Description:            collection.Description,
		ItemCount:              len(items),
		PreviewItems:           previews,
		CreatedAt:              timefmt.RFC3339(collection.CreatedAt),
		UpdatedAt:              timefmt.RFC3339(collection.UpdatedAt),
		OwnedByViewer:          viewerID != nil && *viewerID == collection.UserID,
		ContainsRequestedMedia: containsRequested,
		Visibility:             cmp.Or(collection.Visibility, "public"),
	}
}

func toDetail(collection Collection, owner User, items []CollectionItem, mediaByID map[string]Media, viewerID *string) CollectionDetailResponse {
	responses := make([]CollectionItemResponse, 0, len(items))
	for _, item := range items {
		media, ok := mediaByID[item.MediaID]
		if !ok {
			continue
		}
		responses = append(responses, toItemResponse(item, media))
	}
	return CollectionDetailResponse{
		ID: collection.ID,
		Owner: UserSummaryResponse{
			ID:        owner.ID,
			Username:  owner.Username,
			AvatarURL: owner.AvatarURL,
			Role:      cmp.Or(owner.Role, "user"),
		},
		Name:          collection.Name,
		Slug:          collection.Slug,
		Description:   collection.Description,
		ItemCount:     len(items),
		Items:         responses,
		CreatedAt:     timefmt.RFC3339(collection.CreatedAt),
		UpdatedAt:     timefmt.RFC3339(collection.UpdatedAt),
		OwnedByViewer: viewerID != nil && *viewerID == collection.UserID,
		Visibility:    cmp.Or(collection.Visibility, "public"),
	}
}

func toMediaResponse(media Media) CollectionMediaResponse {
	return CollectionMediaResponse{
		MediaType:    media.MediaType,
		TMDBID:       media.TMDBID,
		Title:        media.Title,
		ReleaseYear:  media.ReleaseYear,
		PosterPath:   media.PosterPath,
		BackdropPath: media.BackdropPath,
		MediaVariant: cmp.Or(media.Variant, "main"),
		ParentTitle:  catalog.SpecialsParentTitle(media.Variant, media.Title),
	}
}

func toItemResponse(item CollectionItem, media Media) CollectionItemResponse {
	return CollectionItemResponse{
		ID:                      item.ID,
		CollectionMediaResponse: toMediaResponse(media),
		Position:                item.Position,
		AddedAt:                 timefmt.RFC3339(item.AddedAt),
	}
}

func cleanName(raw string) (string, error) {
	name := strings.TrimSpace(raw)
	if name == "" {
		return "", NewHTTPError(http.StatusBadRequest, "name is required")
	}
	if len([]rune(name)) > nameMaxLength {
		return "", NewHTTPError(http.StatusBadRequest, "name must be 80 characters or less")
	}
	return name, nil
}

func cleanDescription(raw *string) (*string, error) {
	if raw == nil {
		return nil, nil
	}
	description := strings.TrimSpace(*raw)
	if description == "" {
		return nil, nil
	}
	if len([]rune(description)) > descriptionMaxLength {
		return nil, NewHTTPError(http.StatusBadRequest, "description must be 500 characters or less")
	}
	return &description, nil
}

// slugify drops everything but ASCII letters and digits. A name with no Latin
// letters gets a hash of the full name, so "映画 2024" and "アニメ 2024" differ.
func slugify(value string) (string, error) {
	normalized := norm.NFD.String(strings.ToLower(value))
	var builder strings.Builder
	lastDash := false
	hasLatin, droppedLetters := false, false
	for _, r := range normalized {
		if unicode.Is(unicode.Mn, r) {
			continue
		}
		isLatin := 'a' <= r && r <= 'z'
		if isLatin || ('0' <= r && r <= '9') {
			hasLatin = hasLatin || isLatin
			builder.WriteRune(r)
			lastDash = false
			continue
		}
		droppedLetters = droppedLetters || unicode.IsLetter(r) || unicode.IsNumber(r)
		if builder.Len() > 0 && !lastDash {
			builder.WriteByte('-')
			lastDash = true
		}
	}
	slug := strings.Trim(builder.String(), "-")
	if droppedLetters && !hasLatin {
		hash := sha256.Sum256([]byte(normalized))
		slug = strings.TrimPrefix(slug+"-"+hex.EncodeToString(hash[:4]), "-")
	}
	if slug == "" {
		return "", NewHTTPError(http.StatusBadRequest, "name must include letters or numbers")
	}
	return slug, nil
}

func normalizeMedia(mediaType string, variant string) (string, string, error) {
	mediaType = strings.ToLower(strings.TrimSpace(mediaType))
	if mediaType != "movie" && mediaType != "tv" {
		if mediaType == "" {
			return "", "", NewHTTPError(http.StatusBadRequest, "mediaType is required")
		}
		return "", "", NewHTTPError(http.StatusBadRequest, "Unsupported mediaType: "+mediaType)
	}
	variant = strings.ToLower(strings.TrimSpace(variant))
	if variant == "" {
		variant = "main"
	}
	if variant != "main" && variant != "specials" {
		return "", "", NewHTTPError(http.StatusBadRequest, "Unsupported mediaVariant: "+variant)
	}
	if variant == "specials" && mediaType != "tv" {
		return "", "", NewHTTPError(http.StatusBadRequest, "Specials are TV-only")
	}
	return mediaType, variant, nil
}
