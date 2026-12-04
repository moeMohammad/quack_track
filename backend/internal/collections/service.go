package collections

import (
	"context"
	"crypto/rand"
	"fmt"
	"net/http"
	"strings"
	"time"
	"unicode"

	"golang.org/x/text/unicode/norm"

	"quacktrack/backend/internal/catalog"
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
	CollectionSlugExists(context.Context, string, string) (bool, error)
	PersistCollection(context.Context, Collection) (Collection, error)
	DeleteCollection(context.Context, string) error
	ListCollectionItemsByCollectionIDs(context.Context, []string) ([]CollectionItem, error)
	ListCollectionItems(context.Context, string) ([]CollectionItem, error)
	FindCollectionItemByCollectionAndMedia(context.Context, string, string) (CollectionItem, bool, error)
	FindCollectionItemByIDAndCollection(context.Context, string, string) (CollectionItem, bool, error)
	NextCollectionItemPosition(context.Context, string) (int, error)
	PersistCollectionItem(context.Context, CollectionItem) (CollectionItem, error)
	PersistCollectionItems(context.Context, []CollectionItem) ([]CollectionItem, error)
	DeleteCollectionItem(context.Context, string) error
	ListCollectionMediaByIDs(context.Context, []string) ([]Media, error)
	FindCollectionMedia(context.Context, string, int64, string) (Media, bool, error)
	PersistCollectionMedia(context.Context, Media) (Media, error)
	LibraryEntryExists(context.Context, string, string) (bool, error)
	PersistPlanningLibraryEntry(context.Context, string, string) (string, error)
	CreateCollectionActivity(context.Context, CollectionActivity) error
}

type Catalog interface {
	MediaDetail(context.Context, string, int) (catalog.MediaDetail, error)
	SpecialsDetail(context.Context, int) (catalog.MediaDetail, error)
}

type Service struct {
	store   Store
	catalog Catalog
}

func NewService(store Store, catalogService ...Catalog) *Service {
	var catalogApp Catalog
	if len(catalogService) > 0 {
		catalogApp = catalogService[0]
	}
	return &Service{store: store, catalog: catalogApp}
}

func (s *Service) ListUserCollections(ctx context.Context, username string, viewerID *string) ([]CollectionSummaryResponse, error) {
	user, err := s.requireUser(ctx, username)
	if err != nil {
		return nil, err
	}
	collections, err := s.store.ListCollectionsByUser(ctx, user.ID)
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
		responses = append(responses, toSummary(collection, itemsByCollection[collection.ID], mediaByID, viewerID, nil))
	}
	return responses, nil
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
	items, err := s.store.ListCollectionItems(ctx, collection.ID)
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
	collections, err := s.store.ListCollectionsByUser(ctx, userID)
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
		responses = append(responses, toSummary(collection, itemsByCollection[collection.ID], mediaByID, &userID, requestedMediaID))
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
	exists, err := s.store.CollectionSlugExists(ctx, userID, slug)
	if err != nil {
		return CollectionSummaryResponse{}, err
	}
	if exists {
		return CollectionSummaryResponse{}, NewHTTPError(http.StatusConflict, "Collection name already exists")
	}
	now := time.Now().UTC()
	collection, err := s.store.PersistCollection(ctx, Collection{
		ID:          newID(),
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
	slug, err := slugify(name)
	if err != nil {
		return CollectionSummaryResponse{}, err
	}
	if slug != collection.Slug {
		exists, err := s.store.CollectionSlugExists(ctx, userID, slug)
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
	items, err := s.store.ListCollectionItems(ctx, collectionID)
	if err != nil {
		return CollectionSummaryResponse{}, err
	}
	previewItems := items
	if len(previewItems) > previewLimit {
		previewItems = previewItems[:previewLimit]
	}
	mediaByID, err := s.mediaByID(ctx, previewItems)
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
		ID:           newID(),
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
	items, err := s.store.ListCollectionItems(ctx, collectionID)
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
	ordered, err = s.store.PersistCollectionItems(ctx, ordered)
	if err != nil {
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
	if s.catalog == nil {
		return Media{}, NewHTTPError(http.StatusServiceUnavailable, "Catalog is unavailable")
	}
	var parent *Media
	var detail catalog.MediaDetail
	var err error
	if variant == "specials" {
		if mediaType != "tv" {
			return Media{}, NewHTTPError(http.StatusBadRequest, "Specials are TV-only")
		}
		parentMedia, err := s.resolveOrCreateMedia(ctx, mediaType, tmdbID, "main")
		if err != nil {
			return Media{}, err
		}
		parent = &parentMedia
		detail, err = s.catalog.SpecialsDetail(ctx, int(tmdbID))
	} else {
		if light, ok := s.catalog.(interface {
			MediaMetadata(context.Context, string, int) (catalog.MediaDetail, error)
		}); ok {
			detail, err = light.MediaMetadata(ctx, mediaType, int(tmdbID))
		} else {
			detail, err = s.catalog.MediaDetail(ctx, mediaType, int(tmdbID))
		}
	}
	if err != nil {
		return Media{}, err
	}
	media := Media{
		ID:           newID(),
		MediaType:    mediaType,
		TMDBID:       tmdbID,
		Title:        defaultString(detail.Title, "Untitled"),
		ReleaseYear:  detail.ReleaseYear,
		PosterPath:   detail.PosterPath,
		BackdropPath: detail.BackdropPath,
		Variant:      variant,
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
		Body:           capitalize(libraryStatusBody(media, "planning")),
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

func (s *Service) findMediaByID(ctx context.Context, mediaID string) (Media, bool, error) {
	mediaItems, err := s.store.ListCollectionMediaByIDs(ctx, []string{mediaID})
	if err != nil {
		return Media{}, false, err
	}
	if len(mediaItems) == 0 {
		return Media{}, false, nil
	}
	return mediaItems[0], true, nil
}

func libraryStatusBody(media Media, status string) string {
	switch status {
	case "watching":
		return "started watching " + media.Title
	case "completed":
		if media.MediaType == "movie" {
			return "watched " + media.Title
		}
		return "completed " + media.Title
	case "planning":
		return "plans to watch " + media.Title
	case "paused":
		return "paused " + media.Title
	case "dropped":
		return "dropped " + media.Title
	default:
		return status + " " + media.Title
	}
}

func capitalize(value string) string {
	if value == "" {
		return value
	}
	return strings.ToUpper(value[:1]) + value[1:]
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
		CreatedAt:              formatTime(collection.CreatedAt),
		UpdatedAt:              formatTime(collection.UpdatedAt),
		OwnedByViewer:          viewerID != nil && *viewerID == collection.UserID,
		ContainsRequestedMedia: containsRequested,
		Visibility:             defaultString(collection.Visibility, "public"),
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
			Role:      defaultString(owner.Role, "user"),
		},
		Name:          collection.Name,
		Slug:          collection.Slug,
		Description:   collection.Description,
		ItemCount:     len(items),
		Items:         responses,
		CreatedAt:     formatTime(collection.CreatedAt),
		UpdatedAt:     formatTime(collection.UpdatedAt),
		OwnedByViewer: viewerID != nil && *viewerID == collection.UserID,
		Visibility:    defaultString(collection.Visibility, "public"),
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
		MediaVariant: defaultString(media.Variant, "main"),
		ParentTitle:  parentTitle(media),
	}
}

func toItemResponse(item CollectionItem, media Media) CollectionItemResponse {
	return CollectionItemResponse{
		ID:           item.ID,
		MediaType:    media.MediaType,
		TMDBID:       media.TMDBID,
		Title:        media.Title,
		ReleaseYear:  media.ReleaseYear,
		PosterPath:   media.PosterPath,
		BackdropPath: media.BackdropPath,
		Position:     item.Position,
		AddedAt:      formatTime(item.AddedAt),
		MediaVariant: defaultString(media.Variant, "main"),
		ParentTitle:  parentTitle(media),
	}
}

func parentTitle(media Media) *string {
	if media.Variant != "specials" || media.Title == "" {
		return nil
	}
	suffix := ": Specials"
	if strings.HasSuffix(media.Title, suffix) {
		parent := strings.TrimSuffix(media.Title, suffix)
		return &parent
	}
	return nil
}

func formatTime(value time.Time) string {
	if value.IsZero() {
		return ""
	}
	return value.UTC().Format(time.RFC3339)
}

func defaultString(value string, fallback string) string {
	if strings.TrimSpace(value) == "" {
		return fallback
	}
	return value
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

func slugify(value string) (string, error) {
	normalized := norm.NFD.String(value)
	var builder strings.Builder
	lastDash := false
	for _, r := range normalized {
		if unicode.Is(unicode.Mn, r) {
			continue
		}
		if 'A' <= r && r <= 'Z' {
			r += 'a' - 'A'
		}
		isAlphaNum := ('a' <= r && r <= 'z') || ('0' <= r && r <= '9')
		if isAlphaNum {
			builder.WriteRune(r)
			lastDash = false
			continue
		}
		if builder.Len() > 0 && !lastDash {
			builder.WriteByte('-')
			lastDash = true
		}
	}
	slug := strings.Trim(builder.String(), "-")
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

func newID() string {
	var bytes [16]byte
	if _, err := rand.Read(bytes[:]); err != nil {
		panic(err)
	}
	bytes[6] = (bytes[6] & 0x0f) | 0x40
	bytes[8] = (bytes[8] & 0x3f) | 0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", bytes[0:4], bytes[4:6], bytes[6:8], bytes[8:10], bytes[10:16])
}
