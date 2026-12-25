package collections

import (
	"context"
	"errors"
	"regexp"
	"strconv"
	"testing"
	"time"

	"quacktrack/backend/internal/catalog"
	"quacktrack/backend/internal/testutil"
)

func TestListUserCollectionsReturnsSummariesWithPreviews(t *testing.T) {
	store := NewMemoryStore()
	store.SaveUser(User{ID: "owner-id", Username: "duckfan", Role: "owner", IsActive: true})
	collection := store.SaveCollection(Collection{
		ID:          "collection-id",
		UserID:      "owner-id",
		Name:        "Festival Picks",
		Slug:        "festival-picks",
		Description: new("Small screens, big moods"),
		Visibility:  "public",
		CreatedAt:   parseTime("2026-01-01T00:00:00Z"),
		UpdatedAt:   parseTime("2026-01-02T00:00:00Z"),
	})
	store.SaveMedia(Media{ID: "media-1", MediaType: "movie", TMDBID: 101, Title: "The Quiet Hour", ReleaseYear: new(2026), PosterPath: new("/poster-1.jpg"), Variant: "main"})
	store.SaveMedia(Media{ID: "media-2", MediaType: "tv", TMDBID: 202, Title: "Northwind: Specials", PosterPath: new("/poster-2.jpg"), Variant: "specials"})
	store.SaveItem(CollectionItem{ID: "item-1", CollectionID: collection.ID, MediaID: "media-1", Position: 0, AddedAt: parseTime("2026-01-03T00:00:00Z")})
	store.SaveItem(CollectionItem{ID: "item-2", CollectionID: collection.ID, MediaID: "media-2", Position: 1, AddedAt: parseTime("2026-01-04T00:00:00Z")})
	service := NewService(store, nil)

	results, err := service.ListUserCollections(context.Background(), "DuckFan", new("owner-id"))
	if err != nil {
		t.Fatalf("ListUserCollections returned error: %v", err)
	}
	if len(results) != 1 {
		t.Fatalf("len(results) = %d, want 1", len(results))
	}
	summary := results[0]
	if summary.ID != "collection-id" || summary.ItemCount != 2 || !summary.OwnedByViewer || summary.Visibility != "public" {
		t.Fatalf("summary = %#v, want owned public summary with two items", summary)
	}
	if len(summary.PreviewItems) != 2 || summary.PreviewItems[0].Title != "The Quiet Hour" || summary.PreviewItems[1].ParentTitle == nil || *summary.PreviewItems[1].ParentTitle != "Northwind" {
		t.Fatalf("previewItems = %#v, want ordered media previews with specials parent title", summary.PreviewItems)
	}
}

func TestGetUserCollectionReturnsOrderedDetail(t *testing.T) {
	store := NewMemoryStore()
	store.SaveUser(User{ID: "owner-id", Username: "duckfan", Role: "user", AvatarURL: new("https://cdn.example.com/a.webp"), IsActive: true})
	store.SaveCollection(Collection{ID: "collection-id", UserID: "owner-id", Name: "Festival Picks", Slug: "festival-picks", Visibility: "public"})
	store.SaveMedia(Media{ID: "media-1", MediaType: "movie", TMDBID: 101, Title: "The Quiet Hour", Variant: "main"})
	store.SaveItem(CollectionItem{ID: "item-1", CollectionID: "collection-id", MediaID: "media-1", Position: 0, AddedAt: parseTime("2026-01-03T00:00:00Z")})
	service := NewService(store, nil)

	detail, err := service.GetUserCollection(context.Background(), "duckfan", "festival-picks", new("viewer-id"))
	if err != nil {
		t.Fatalf("GetUserCollection returned error: %v", err)
	}
	if detail.ID != "collection-id" || detail.Owner.Username != "duckfan" || detail.OwnedByViewer || detail.ItemCount != 1 {
		t.Fatalf("detail = %#v, want public collection detail owned by duckfan", detail)
	}
	if len(detail.Items) != 1 || detail.Items[0].ID != "item-1" || detail.Items[0].MediaType != "movie" {
		t.Fatalf("items = %#v, want ordered item response", detail.Items)
	}
}

func TestCollectionsRejectInactiveUsersAndMissingCollections(t *testing.T) {
	store := NewMemoryStore()
	store.SaveUser(User{ID: "owner-id", Username: "deleted", IsActive: false})
	service := NewService(store, nil)

	_, err := service.ListUserCollections(context.Background(), "deleted", nil)
	testutil.AssertHTTPError(t, err, 404, "User not found")

	store.SaveUser(User{ID: "active-id", Username: "active", IsActive: true})
	_, err = service.GetUserCollection(context.Background(), "active", "missing", nil)
	testutil.AssertHTTPError(t, err, 404, "Collection not found")
}

func TestCreateCollectionSlugifiesAndRejectsDuplicate(t *testing.T) {
	store := NewMemoryStore()
	service := NewService(store, nil)

	created, err := service.CreateCollection(context.Background(), "owner-id", CreateCollectionRequest{
		Name:        "  Halloween Night!  ",
		Description: new("  Spooky picks  "),
	})
	if err != nil {
		t.Fatalf("CreateCollection returned error: %v", err)
	}
	if created.ID == "" || created.Name != "Halloween Night!" || created.Slug != "halloween-night" || created.Description == nil || *created.Description != "Spooky picks" || !created.OwnedByViewer {
		t.Fatalf("created = %#v, want slugified owned summary", created)
	}

	_, err = service.CreateCollection(context.Background(), "owner-id", CreateCollectionRequest{Name: "Halloween Night"})
	testutil.AssertHTTPError(t, err, 409, "Collection name already exists")
}

func TestCreateCollectionAcceptsNamesInAnyScript(t *testing.T) {
	service := NewService(NewMemoryStore(), nil)
	slugs := map[string]bool{}
	for _, name := range []string{"أفلام", "映画", "映画 2024", "アニメ 2024", "2024", "Café 映画"} {
		created, err := service.CreateCollection(context.Background(), "owner-id", CreateCollectionRequest{Name: name})
		if err != nil {
			t.Fatalf("CreateCollection(%q) returned error: %v", name, err)
		}
		if !regexp.MustCompile(`^[a-z0-9]+(?:-[a-z0-9]+)*$`).MatchString(created.Slug) {
			t.Fatalf("slug for %q = %q, want ASCII letters, digits and dashes", name, created.Slug)
		}
		slugs[created.Slug] = true
	}
	if len(slugs) != 6 || !slugs["2024"] || !slugs["cafe"] {
		t.Fatalf("slugs = %v, want six different ones including 2024 and cafe", slugs)
	}

	_, err := service.CreateCollection(context.Background(), "owner-id", CreateCollectionRequest{Name: "映画"})
	testutil.AssertHTTPError(t, err, 409, "Collection name already exists")
	_, err = service.CreateCollection(context.Background(), "owner-id", CreateCollectionRequest{Name: "!!!"})
	testutil.AssertHTTPError(t, err, 400, "name must include letters or numbers")
}

func TestUpdateCollectionKeepsTheAddressUntilTheNameChanges(t *testing.T) {
	store := NewMemoryStore()
	collection := store.SaveCollection(Collection{ID: "collection-id", UserID: "owner-id", Name: "映画 2024", Slug: "2024", Visibility: "public"})
	service := NewService(store, nil)

	updated, err := service.UpdateCollection(context.Background(), "owner-id", collection.ID, UpdateCollectionRequest{Name: "映画 2024", Description: new("Favourites")})
	if err != nil || updated.Slug != "2024" {
		t.Fatalf("description edit = %#v err=%v, want slug 2024", updated, err)
	}
	updated, err = service.UpdateCollection(context.Background(), "owner-id", collection.ID, UpdateCollectionRequest{Name: "Films"})
	if err != nil || updated.Slug != "films" {
		t.Fatalf("rename = %#v err=%v, want slug films", updated, err)
	}
}

func TestAddItemReturnsTheSpecialsLookupError(t *testing.T) {
	store := NewMemoryStore()
	collection := store.SaveCollection(Collection{ID: "collection-id", UserID: "owner-id", Name: "Festival Picks", Slug: "festival-picks", Visibility: "public"})
	lookupErr := errors.New("tmdb unavailable")
	service := NewService(store, &fakeCatalog{specialsErr: lookupErr})

	_, err := service.AddItem(context.Background(), "owner-id", collection.ID, AddCollectionItemRequest{MediaType: "tv", TMDBID: 202, MediaVariant: "specials"})

	if !errors.Is(err, lookupErr) {
		t.Fatalf("AddItem error = %v, want the lookup error", err)
	}
	if _, ok, _ := store.FindCollectionMedia(context.Background(), "tv", 202, "specials"); ok || len(store.items) != 0 {
		t.Fatalf("specials saved=%v items=%d, want nothing stored", ok, len(store.items))
	}
}

func TestListCurrentUserCollectionsMarksRequestedMedia(t *testing.T) {
	store := NewMemoryStore()
	collection := store.SaveCollection(Collection{ID: "collection-id", UserID: "owner-id", Name: "Festival Picks", Slug: "festival-picks", Visibility: "public"})
	store.SaveMedia(Media{ID: "media-id", MediaType: "movie", TMDBID: 101, Title: "The Quiet Hour", Variant: "main"})
	store.SaveItem(CollectionItem{ID: "item-id", CollectionID: collection.ID, MediaID: "media-id", Position: 0})
	service := NewService(store, nil)

	results, err := service.ListCurrentUserCollections(context.Background(), "owner-id", "movie", new(int64(101)), "main")
	if err != nil {
		t.Fatalf("ListCurrentUserCollections returned error: %v", err)
	}
	if len(results) != 1 || !results[0].OwnedByViewer || !results[0].ContainsRequestedMedia {
		t.Fatalf("results = %#v, want owned collection containing requested media", results)
	}
}

func TestCollectionOwnerAddRemoveAndReorderItems(t *testing.T) {
	store := NewMemoryStore()
	store.SaveUser(User{ID: "owner-id", Username: "owner", Role: "user", IsActive: true})
	collection := store.SaveCollection(Collection{ID: "collection-id", UserID: "owner-id", Name: "Festival Picks", Slug: "festival-picks", Visibility: "public"})
	service := NewService(store, &fakeCatalog{
		details: map[string]catalog.MediaDetail{
			"movie:101": {ID: 101, MediaType: "movie", Title: "The Quiet Hour", ReleaseYear: new(2026), PosterPath: new("/quiet.jpg"),
				ReleaseDate: new("2026-03-01"), Rating10: new(7.5), VoteCount: new(300), Runtime: new(102), Adult: true, Genres: []string{"Drama"}},
			"movie:102": {ID: 102, MediaType: "movie", Title: "Second Film", ReleaseYear: new(2027), PosterPath: new("/second.jpg")},
		},
	})

	first, err := service.AddItem(context.Background(), "owner-id", collection.ID, AddCollectionItemRequest{MediaType: "movie", TMDBID: 101})
	if err != nil {
		t.Fatalf("AddItem first returned error: %v", err)
	}
	firstMedia, ok, err := store.FindCollectionMedia(context.Background(), "movie", 101, "main")
	if err != nil || !ok {
		t.Fatalf("FindMedia returned media=%#v ok=%v err=%v, want saved media", firstMedia, ok, err)
	}
	if *firstMedia.ReleaseDate != "2026-03-01" || *firstMedia.Rating10 != 7.5 || *firstMedia.VoteCount != 300 || *firstMedia.RuntimeMinutes != 102 || !firstMedia.IsAdult || len(firstMedia.Genres) != 1 {
		t.Fatalf("saved media = %#v, want all catalog metadata", firstMedia)
	}
	planning, _ := store.LibraryEntryExists(context.Background(), "owner-id", firstMedia.ID)
	if first.ID == "" || first.Position != 0 || first.Title != "The Quiet Hour" || !planning {
		t.Fatalf("first = %#v planning=%v, want first item and planning entry", first, planning)
	}
	activities := store.CollectionActivities()
	if len(activities) != 1 || activities[0].Body != "Plans to watch The Quiet Hour" || activities[0].Metadata != `{"status":"planning","previousStatus":null}` {
		t.Fatalf("activities after first add = %#v", activities)
	}

	duplicate, err := service.AddItem(context.Background(), "owner-id", collection.ID, AddCollectionItemRequest{MediaType: "movie", TMDBID: 101})
	if err != nil {
		t.Fatalf("AddItem duplicate returned error: %v", err)
	}
	if duplicate.ID != first.ID || len(store.items) != 1 {
		t.Fatalf("duplicate = %#v itemCount=%d, want existing item only", duplicate, len(store.items))
	}
	if got := store.CollectionActivities(); len(got) != 1 {
		t.Fatalf("activities after duplicate = %#v, want no duplicate activity", got)
	}

	second, err := service.AddItem(context.Background(), "owner-id", collection.ID, AddCollectionItemRequest{MediaType: "movie", TMDBID: 102})
	if err != nil {
		t.Fatalf("AddItem second returned error: %v", err)
	}
	if second.Position != 1 {
		t.Fatalf("second position = %d, want 1", second.Position)
	}

	detail, err := service.ReorderItems(context.Background(), "owner-id", collection.ID, ReorderCollectionItemsRequest{ItemIDs: []string{second.ID, first.ID}})
	if err != nil {
		t.Fatalf("ReorderItems returned error: %v", err)
	}
	if len(detail.Items) != 2 || detail.Items[0].ID != second.ID || detail.Items[0].Position != 0 || detail.Items[1].ID != first.ID || detail.Items[1].Position != 1 {
		t.Fatalf("reordered items = %#v, want second then first", detail.Items)
	}

	if err := service.RemoveItem(context.Background(), "owner-id", collection.ID, first.ID); err != nil {
		t.Fatalf("RemoveItem returned error: %v", err)
	}
	items, err := store.ListCollectionItemsByCollectionIDs(context.Background(), []string{collection.ID})
	if err != nil {
		t.Fatalf("ListCollectionItemsByCollectionIDs returned error: %v", err)
	}
	planning, _ = store.LibraryEntryExists(context.Background(), "owner-id", firstMedia.ID)
	if len(items) != 1 || items[0].ID != second.ID || !planning {
		t.Fatalf("items=%#v planning=%v, want removed collection item but library entry retained", items, planning)
	}
}

func TestCollectionOwnerMutationsValidateOwnershipAndOrder(t *testing.T) {
	store := NewMemoryStore()
	collection := store.SaveCollection(Collection{ID: "collection-id", UserID: "owner-id", Name: "Festival Picks", Slug: "festival-picks", Visibility: "public"})
	store.SaveMedia(Media{ID: "media-id", MediaType: "movie", TMDBID: 101, Title: "The Quiet Hour", Variant: "main"})
	store.SaveItem(CollectionItem{ID: "item-id", CollectionID: collection.ID, MediaID: "media-id", Position: 0})
	service := NewService(store, nil)

	_, err := service.UpdateCollection(context.Background(), "other-id", collection.ID, UpdateCollectionRequest{Name: "Other"})
	testutil.AssertHTTPError(t, err, 403, "Collection not found")

	_, err = service.ReorderItems(context.Background(), "owner-id", collection.ID, ReorderCollectionItemsRequest{ItemIDs: []string{}})
	testutil.AssertHTTPError(t, err, 400, "itemIds must match the collection items")
}

type fakeCatalog struct {
	details     map[string]catalog.MediaDetail
	specialsErr error
}

func (f *fakeCatalog) MediaMetadata(_ context.Context, mediaType string, tmdbID int) (catalog.MediaDetail, error) {
	if detail, ok := f.details[mediaType+":"+strconv.Itoa(tmdbID)]; ok {
		return detail, nil
	}
	return catalog.MediaDetail{ID: tmdbID, MediaType: mediaType, Title: "Untitled"}, nil
}

func (f *fakeCatalog) SpecialsDetail(_ context.Context, tmdbID int) (catalog.MediaDetail, error) {
	return catalog.MediaDetail{ID: tmdbID, MediaType: "tv", Title: "Untitled: Specials", MediaVariant: "specials"}, f.specialsErr
}

func parseTime(value string) time.Time {
	parsed, err := time.Parse(time.RFC3339, value)
	if err != nil {
		panic(err)
	}
	return parsed
}
