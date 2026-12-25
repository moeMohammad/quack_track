package httpapi

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"quacktrack/backend/internal/collections"
)

func TestPublicUserCollectionRoutes(t *testing.T) {
	collectionApp := &fakeCollections{
		summaries: []collections.CollectionSummaryResponse{{
			ID:            "collection-id",
			Name:          "Festival Picks",
			Slug:          "festival-picks",
			ItemCount:     2,
			PreviewItems:  []collections.CollectionMediaResponse{{MediaType: "movie", TMDBID: 101, Title: "The Quiet Hour", MediaVariant: "main"}},
			OwnedByViewer: true,
			Visibility:    "public",
		}},
		detail: collections.CollectionDetailResponse{
			ID:    "collection-id",
			Owner: collections.UserSummaryResponse{ID: "owner-id", Username: "duckfan", Role: "user"},
			Name:  "Festival Picks",
			Slug:  "festival-picks",
			Items: []collections.CollectionItemResponse{{
				ID:           "item-id",
				MediaType:    "movie",
				TMDBID:       101,
				Title:        "The Quiet Hour",
				Position:     0,
				MediaVariant: "main",
			}},
			ItemCount:  1,
			Visibility: "public",
		},
	}
	app := &fakeApp{authUser: AuthUser{ID: "viewer-id", Username: "viewer", Role: "user"}}
	server := NewServer(ServerConfig{SessionCookieName: "qt_session", App: app, Collections: collectionApp})

	listResponse := serve(server, signedIn(http.MethodGet, "/api/users/duckfan/collections", ""))
	if listResponse.Code != http.StatusOK || !strings.Contains(listResponse.Body.String(), `"slug":"festival-picks"`) {
		t.Fatalf("list status=%d body=%s, want collection summary", listResponse.Code, listResponse.Body.String())
	}
	if collectionApp.listUsername != "duckfan" || collectionApp.listViewerID == nil || *collectionApp.listViewerID != "viewer-id" {
		t.Fatalf("list args username=%q viewer=%#v, want duckfan/viewer-id", collectionApp.listUsername, collectionApp.listViewerID)
	}

	detailResponse := serve(server, httptest.NewRequest(http.MethodGet, "/api/users/duckfan/collections/festival-picks", nil))
	if detailResponse.Code != http.StatusOK || !strings.Contains(detailResponse.Body.String(), `"owner":{"id":"owner-id","username":"duckfan"`) {
		t.Fatalf("detail status=%d body=%s, want collection detail", detailResponse.Code, detailResponse.Body.String())
	}
	if collectionApp.detailUsername != "duckfan" || collectionApp.detailSlug != "festival-picks" || collectionApp.detailViewerID != nil {
		t.Fatalf("detail args username=%q slug=%q viewer=%#v, want duckfan/festival-picks/nil", collectionApp.detailUsername, collectionApp.detailSlug, collectionApp.detailViewerID)
	}
}

func TestOwnerCollectionMutationRoutes(t *testing.T) {
	collectionApp := &fakeCollections{
		summary: collections.CollectionSummaryResponse{
			ID:            "collection-id",
			Name:          "Halloween",
			Slug:          "halloween",
			Description:   new("Spooky picks"),
			OwnedByViewer: true,
			Visibility:    "public",
		},
		item: collections.CollectionItemResponse{
			ID:           "item-id",
			MediaType:    "movie",
			TMDBID:       101,
			Title:        "The Quiet Hour",
			Position:     0,
			MediaVariant: "main",
		},
	}
	app := &fakeApp{authUser: AuthUser{ID: "viewer-id", Username: "viewer", Role: "user"}}
	server := NewServer(ServerConfig{SessionCookieName: "qt_session", App: app, Collections: collectionApp})

	listMineResponse := serve(server, signedIn(http.MethodGet, "/api/collections?mediaType=movie&tmdbId=101&mediaVariant=main", ""))
	if listMineResponse.Code != http.StatusOK || collectionApp.listMineUserID != "viewer-id" || collectionApp.listMineMediaType != "movie" || collectionApp.listMineTMDBID == nil || *collectionApp.listMineTMDBID != 101 || collectionApp.listMineVariant != "main" {
		t.Fatalf("list mine status=%d args user=%q media=%q tmdb=%#v variant=%q", listMineResponse.Code, collectionApp.listMineUserID, collectionApp.listMineMediaType, collectionApp.listMineTMDBID, collectionApp.listMineVariant)
	}

	createResponse := serve(server, signedIn(http.MethodPost, "/api/collections", `{"name":"Halloween","description":"Spooky picks"}`))
	if createResponse.Code != http.StatusCreated || !strings.Contains(createResponse.Body.String(), `"slug":"halloween"`) {
		t.Fatalf("create status=%d body=%s, want created summary", createResponse.Code, createResponse.Body.String())
	}
	if collectionApp.createdUserID != "viewer-id" || collectionApp.createdRequest.Name != "Halloween" || collectionApp.createdRequest.Description == nil || *collectionApp.createdRequest.Description != "Spooky picks" {
		t.Fatalf("create args user=%q request=%#v, want viewer Halloween", collectionApp.createdUserID, collectionApp.createdRequest)
	}

	updateResponse := serve(server, signedIn(http.MethodPatch, "/api/collections/collection-id", `{"name":"Halloween 2"}`))
	if updateResponse.Code != http.StatusOK || collectionApp.updatedUserID != "viewer-id" || collectionApp.updatedCollectionID != "collection-id" || collectionApp.updatedRequest.Name != "Halloween 2" {
		t.Fatalf("update status=%d args user=%q id=%q request=%#v", updateResponse.Code, collectionApp.updatedUserID, collectionApp.updatedCollectionID, collectionApp.updatedRequest)
	}

	addResponse := serve(server, signedIn(http.MethodPost, "/api/collections/collection-id/items", `{"mediaType":"movie","tmdbId":101}`))
	if addResponse.Code != http.StatusOK || !strings.Contains(addResponse.Body.String(), `"title":"The Quiet Hour"`) {
		t.Fatalf("add status=%d body=%s, want item response", addResponse.Code, addResponse.Body.String())
	}
	if collectionApp.addUserID != "viewer-id" || collectionApp.addCollectionID != "collection-id" || collectionApp.addRequest.MediaType != "movie" || collectionApp.addRequest.TMDBID != 101 {
		t.Fatalf("add args user=%q collection=%q request=%#v, want viewer-id/collection-id/movie 101", collectionApp.addUserID, collectionApp.addCollectionID, collectionApp.addRequest)
	}

	reorderResponse := serve(server, signedIn(http.MethodPut, "/api/collections/collection-id/items/order", `{"itemIds":["item-id"]}`))
	if reorderResponse.Code != http.StatusOK || collectionApp.reorderUserID != "viewer-id" || collectionApp.reorderCollectionID != "collection-id" || len(collectionApp.reorderRequest.ItemIDs) != 1 || collectionApp.reorderRequest.ItemIDs[0] != "item-id" {
		t.Fatalf("reorder status=%d user=%q collection=%q request=%#v, want viewer-id/collection-id/item-id reorder", reorderResponse.Code, collectionApp.reorderUserID, collectionApp.reorderCollectionID, collectionApp.reorderRequest)
	}

	removeResponse := serve(server, signedIn(http.MethodDelete, "/api/collections/collection-id/items/item-id", ""))
	if removeResponse.Code != http.StatusNoContent || collectionApp.removedUserID != "viewer-id" || collectionApp.removedCollectionID != "collection-id" || collectionApp.removedItemID != "item-id" {
		t.Fatalf("remove status=%d user=%q collection=%q item=%q, want no content viewer-id/collection-id/item-id", removeResponse.Code, collectionApp.removedUserID, collectionApp.removedCollectionID, collectionApp.removedItemID)
	}

	deleteResponse := serve(server, signedIn(http.MethodDelete, "/api/collections/collection-id", ""))
	if deleteResponse.Code != http.StatusNoContent || collectionApp.deletedUserID != "viewer-id" || collectionApp.deletedCollectionID != "collection-id" {
		t.Fatalf("delete status=%d user=%q collection=%q, want no content viewer-id/collection-id", deleteResponse.Code, collectionApp.deletedUserID, collectionApp.deletedCollectionID)
	}
}

type fakeCollections struct {
	summaries           []collections.CollectionSummaryResponse
	summary             collections.CollectionSummaryResponse
	detail              collections.CollectionDetailResponse
	item                collections.CollectionItemResponse
	listUsername        string
	listViewerID        *string
	detailUsername      string
	detailSlug          string
	detailViewerID      *string
	listMineUserID      string
	listMineMediaType   string
	listMineTMDBID      *int64
	listMineVariant     string
	createdUserID       string
	createdRequest      collections.CreateCollectionRequest
	updatedUserID       string
	updatedCollectionID string
	updatedRequest      collections.UpdateCollectionRequest
	deletedUserID       string
	deletedCollectionID string
	addUserID           string
	addCollectionID     string
	addRequest          collections.AddCollectionItemRequest
	removedUserID       string
	removedCollectionID string
	removedItemID       string
	reorderUserID       string
	reorderCollectionID string
	reorderRequest      collections.ReorderCollectionItemsRequest
}

func (f *fakeCollections) ListUserCollections(_ context.Context, username string, viewerID *string) ([]collections.CollectionSummaryResponse, error) {
	f.listUsername = username
	f.listViewerID = viewerID
	return f.summaries, nil
}

func (f *fakeCollections) GetUserCollection(_ context.Context, username string, slug string, viewerID *string) (collections.CollectionDetailResponse, error) {
	f.detailUsername = username
	f.detailSlug = slug
	f.detailViewerID = viewerID
	return f.detail, nil
}

func (f *fakeCollections) ListCurrentUserCollections(_ context.Context, userID string, mediaType string, tmdbID *int64, variant string) ([]collections.CollectionSummaryResponse, error) {
	f.listMineUserID = userID
	f.listMineMediaType = mediaType
	f.listMineTMDBID = tmdbID
	f.listMineVariant = variant
	return f.summaries, nil
}

func (f *fakeCollections) CreateCollection(_ context.Context, userID string, request collections.CreateCollectionRequest) (collections.CollectionSummaryResponse, error) {
	f.createdUserID = userID
	f.createdRequest = request
	return f.summary, nil
}

func (f *fakeCollections) UpdateCollection(_ context.Context, userID string, collectionID string, request collections.UpdateCollectionRequest) (collections.CollectionSummaryResponse, error) {
	f.updatedUserID = userID
	f.updatedCollectionID = collectionID
	f.updatedRequest = request
	return f.summary, nil
}

func (f *fakeCollections) DeleteCollection(_ context.Context, userID string, collectionID string) error {
	f.deletedUserID = userID
	f.deletedCollectionID = collectionID
	return nil
}

func (f *fakeCollections) AddItem(_ context.Context, userID string, collectionID string, request collections.AddCollectionItemRequest) (collections.CollectionItemResponse, error) {
	f.addUserID = userID
	f.addCollectionID = collectionID
	f.addRequest = request
	return f.item, nil
}

func (f *fakeCollections) RemoveItem(_ context.Context, userID string, collectionID string, itemID string) error {
	f.removedUserID = userID
	f.removedCollectionID = collectionID
	f.removedItemID = itemID
	return nil
}

func (f *fakeCollections) ReorderItems(_ context.Context, userID string, collectionID string, request collections.ReorderCollectionItemsRequest) (collections.CollectionDetailResponse, error) {
	f.reorderUserID = userID
	f.reorderCollectionID = collectionID
	f.reorderRequest = request
	return f.detail, nil
}
