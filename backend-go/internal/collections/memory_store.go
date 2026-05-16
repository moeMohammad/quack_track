package collections

import (
	"context"
	"sort"
	"strings"
	"sync"
)

type MemoryStore struct {
	mu             sync.Mutex
	users          map[string]User
	collections    map[string]Collection
	items          map[string]CollectionItem
	media          map[string]Media
	libraryEntries map[string]string
	activities     []CollectionActivity
}

func NewMemoryStore() *MemoryStore {
	return &MemoryStore{
		users:          map[string]User{},
		collections:    map[string]Collection{},
		items:          map[string]CollectionItem{},
		media:          map[string]Media{},
		libraryEntries: map[string]string{},
		activities:     []CollectionActivity{},
	}
}

func (s *MemoryStore) SaveUser(user User) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.users[user.ID] = user
}

func (s *MemoryStore) SaveCollection(collection Collection) Collection {
	s.mu.Lock()
	defer s.mu.Unlock()
	if collection.Visibility == "" {
		collection.Visibility = "public"
	}
	s.collections[collection.ID] = collection
	return collection
}

func (s *MemoryStore) SaveItem(item CollectionItem) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.items[item.ID] = item
}

func (s *MemoryStore) SaveMedia(media Media) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if media.Variant == "" {
		media.Variant = "main"
	}
	s.media[media.ID] = media
}

func (s *MemoryStore) FindCollectionUserByUsername(_ context.Context, username string) (User, bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, user := range s.users {
		if strings.EqualFold(user.Username, username) {
			return user, true, nil
		}
	}
	return User{}, false, nil
}

func (s *MemoryStore) FindCollectionUserByID(_ context.Context, userID string) (User, bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	user, ok := s.users[userID]
	return user, ok, nil
}

func (s *MemoryStore) ListCollectionsByUser(_ context.Context, userID string) ([]Collection, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	collections := make([]Collection, 0)
	for _, collection := range s.collections {
		if collection.UserID == userID {
			collections = append(collections, collection)
		}
	}
	sort.SliceStable(collections, func(i, j int) bool {
		return collections[i].CreatedAt.After(collections[j].CreatedAt)
	})
	return collections, nil
}

func (s *MemoryStore) FindCollectionByUserAndSlug(_ context.Context, userID string, slug string) (Collection, bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, collection := range s.collections {
		if collection.UserID == userID && collection.Slug == slug {
			return collection, true, nil
		}
	}
	return Collection{}, false, nil
}

func (s *MemoryStore) FindCollectionByID(_ context.Context, collectionID string) (Collection, bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	collection, ok := s.collections[collectionID]
	return collection, ok, nil
}

func (s *MemoryStore) CollectionSlugExists(_ context.Context, userID string, slug string) (bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, collection := range s.collections {
		if collection.UserID == userID && collection.Slug == slug {
			return true, nil
		}
	}
	return false, nil
}

func (s *MemoryStore) PersistCollection(_ context.Context, collection Collection) (Collection, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if collection.ID == "" {
		collection.ID = newID()
	}
	if collection.Visibility == "" {
		collection.Visibility = "public"
	}
	if collection.CreatedAt.IsZero() {
		collection.CreatedAt = collection.UpdatedAt
	}
	s.collections[collection.ID] = collection
	return collection, nil
}

func (s *MemoryStore) DeleteCollection(_ context.Context, collectionID string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.collections, collectionID)
	for id, item := range s.items {
		if item.CollectionID == collectionID {
			delete(s.items, id)
		}
	}
	return nil
}

func (s *MemoryStore) ListCollectionItemsByCollectionIDs(_ context.Context, collectionIDs []string) ([]CollectionItem, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	wanted := map[string]bool{}
	for _, id := range collectionIDs {
		wanted[id] = true
	}
	items := make([]CollectionItem, 0)
	for _, item := range s.items {
		if wanted[item.CollectionID] {
			items = append(items, item)
		}
	}
	sortItems(items)
	return items, nil
}

func (s *MemoryStore) ListCollectionItems(_ context.Context, collectionID string) ([]CollectionItem, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	items := make([]CollectionItem, 0)
	for _, item := range s.items {
		if item.CollectionID == collectionID {
			items = append(items, item)
		}
	}
	sortItems(items)
	return items, nil
}

func (s *MemoryStore) FindCollectionItemByCollectionAndMedia(_ context.Context, collectionID string, mediaID string) (CollectionItem, bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, item := range s.items {
		if item.CollectionID == collectionID && item.MediaID == mediaID {
			return item, true, nil
		}
	}
	return CollectionItem{}, false, nil
}

func (s *MemoryStore) FindCollectionItemByIDAndCollection(_ context.Context, itemID string, collectionID string) (CollectionItem, bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	item, ok := s.items[itemID]
	if !ok || item.CollectionID != collectionID {
		return CollectionItem{}, false, nil
	}
	return item, true, nil
}

func (s *MemoryStore) NextCollectionItemPosition(_ context.Context, collectionID string) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	next := 0
	for _, item := range s.items {
		if item.CollectionID == collectionID && item.Position >= next {
			next = item.Position + 1
		}
	}
	return next, nil
}

func (s *MemoryStore) PersistCollectionItem(_ context.Context, item CollectionItem) (CollectionItem, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if item.ID == "" {
		item.ID = newID()
	}
	s.items[item.ID] = item
	return item, nil
}

func (s *MemoryStore) PersistCollectionItems(_ context.Context, items []CollectionItem) ([]CollectionItem, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, item := range items {
		s.items[item.ID] = item
	}
	return items, nil
}

func (s *MemoryStore) DeleteCollectionItem(_ context.Context, itemID string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.items, itemID)
	return nil
}

func (s *MemoryStore) ListCollectionMediaByIDs(_ context.Context, ids []string) ([]Media, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	mediaItems := make([]Media, 0, len(ids))
	for _, id := range ids {
		if media, ok := s.media[id]; ok {
			mediaItems = append(mediaItems, media)
		}
	}
	return mediaItems, nil
}

func (s *MemoryStore) FindCollectionMedia(_ context.Context, mediaType string, tmdbID int64, variant string) (Media, bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, media := range s.media {
		if media.MediaType == mediaType && media.TMDBID == tmdbID && defaultString(media.Variant, "main") == variant {
			return media, true, nil
		}
	}
	return Media{}, false, nil
}

func (s *MemoryStore) PersistCollectionMedia(_ context.Context, media Media) (Media, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if media.ID == "" {
		media.ID = newID()
	}
	if media.Variant == "" {
		media.Variant = "main"
	}
	s.media[media.ID] = media
	return media, nil
}

func (s *MemoryStore) LibraryEntryExists(_ context.Context, userID string, mediaID string) (bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	_, ok := s.libraryEntries[libraryEntryKey(userID, mediaID)]
	return ok, nil
}

func (s *MemoryStore) PersistPlanningLibraryEntry(_ context.Context, userID string, mediaID string) (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	entryID := newID()
	s.libraryEntries[libraryEntryKey(userID, mediaID)] = entryID
	return entryID, nil
}

func (s *MemoryStore) CreateCollectionActivity(_ context.Context, activity CollectionActivity) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.activities = append(s.activities, activity)
	return nil
}

func (s *MemoryStore) CollectionActivities() []CollectionActivity {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]CollectionActivity, len(s.activities))
	copy(out, s.activities)
	return out
}

func (s *MemoryStore) HasPlanningLibraryEntry(userID string, mediaID string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	_, ok := s.libraryEntries[libraryEntryKey(userID, mediaID)]
	return ok
}

func libraryEntryKey(userID string, mediaID string) string {
	return userID + ":" + mediaID
}

func sortItems(items []CollectionItem) {
	sort.SliceStable(items, func(i, j int) bool {
		if items[i].CollectionID != items[j].CollectionID {
			return items[i].CollectionID < items[j].CollectionID
		}
		if items[i].Position != items[j].Position {
			return items[i].Position < items[j].Position
		}
		return items[i].AddedAt.Before(items[j].AddedAt)
	})
}
