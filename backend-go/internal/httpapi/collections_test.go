package httpapi

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"quacktrack/backend-go/internal/collections"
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

	list := httptest.NewRequest(http.MethodGet, "/api/users/duckfan/collections", nil)
	list.AddCookie(&http.Cookie{Name: "qt_session", Value: "raw-session-token"})
	listResponse := httptest.NewRecorder()
	server.ServeHTTP(listResponse, list)
	if listResponse.Code != http.StatusOK || !strings.Contains(listResponse.Body.String(), `"slug":"festival-picks"`) {
		t.Fatalf("list status=%d body=%s, want collection summary", listResponse.Code, listResponse.Body.String())
	}
	if collectionApp.listUsername != "duckfan" || collectionApp.listViewerID == nil || *collectionApp.listViewerID != "viewer-id" {
		t.Fatalf("list args username=%q viewer=%#v, want duckfan/viewer-id", collectionApp.listUsername, collectionApp.listViewerID)
	}

	detail := httptest.NewRequest(http.MethodGet, "/api/users/duckfan/collections/festival-picks", nil)
	detailResponse := httptest.NewRecorder()
	server.ServeHTTP(detailResponse, detail)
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
			Description:   pointer("Spooky picks"),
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
		detail: collections.CollectionDetailResponse{
			ID:    "collection-id",
			Owner: collections.UserSummaryResponse{ID: "viewer-id", Username: "viewer", Role: "user"},
			Name:  "Halloween",
			Slug:  "halloween",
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

	listMine := httptest.NewRequest(http.MethodGet, "/api/collections?mediaType=movie&tmdbId=101&mediaVariant=main", nil)
	listMine.AddCookie(&http.Cookie{Name: "qt_session", Value: "raw-session-token"})
	listMineResponse := httptest.NewRecorder()
	server.ServeHTTP(listMineResponse, listMine)
	if listMineResponse.Code != http.StatusOK || collectionApp.listMineUserID != "viewer-id" || collectionApp.listMineMediaType != "movie" || collectionApp.listMineTMDBID == nil || *collectionApp.listMineTMDBID != 101 {
		t.Fatalf("list mine status=%d args user=%q media=%q tmdb=%#v", listMineResponse.Code, collectionApp.listMineUserID, collectionApp.listMineMediaType, collectionApp.listMineTMDBID)
	}

	create := httptest.NewRequest(http.MethodPost, "/api/collections", strings.NewReader(`{"name":"Halloween","description":"Spooky picks"}`))
	create.AddCookie(&http.Cookie{Name: "qt_session", Value: "raw-session-token"})
	createResponse := httptest.NewRecorder()
	server.ServeHTTP(createResponse, create)
	if createResponse.Code != http.StatusCreated || !strings.Contains(createResponse.Body.String(), `"slug":"halloween"`) {
		t.Fatalf("create status=%d body=%s, want created summary", createResponse.Code, createResponse.Body.String())
	}
	if collectionApp.createdUserID != "viewer-id" || collectionApp.createdRequest.Name != "Halloween" || collectionApp.createdRequest.Description == nil || *collectionApp.createdRequest.Description != "Spooky picks" {
		t.Fatalf("create args user=%q request=%#v, want viewer Halloween", collectionApp.createdUserID, collectionApp.createdRequest)
	}

	update := httptest.NewRequest(http.MethodPatch, "/api/collections/collection-id", strings.NewReader(`{"name":"Halloween 2"}`))
	update.AddCookie(&http.Cookie{Name: "qt_session", Value: "raw-session-token"})
	updateResponse := httptest.NewRecorder()
	server.ServeHTTP(updateResponse, update)
	if updateResponse.Code != http.StatusOK || collectionApp.updatedCollectionID != "collection-id" || collectionApp.updatedRequest.Name != "Halloween 2" {
		t.Fatalf("update status=%d args id=%q request=%#v", updateResponse.Code, collectionApp.updatedCollectionID, collectionApp.updatedRequest)
	}

	add := httptest.NewRequest(http.MethodPost, "/api/collections/collection-id/items", strings.NewReader(`{"mediaType":"movie","tmdbId":101}`))
	add.AddCookie(&http.Cookie{Name: "qt_session", Value: "raw-session-token"})
	addResponse := httptest.NewRecorder()
	server.ServeHTTP(addResponse, add)
	if addResponse.Code != http.StatusOK || !strings.Contains(addResponse.Body.String(), `"title":"The Quiet Hour"`) {
		t.Fatalf("add status=%d body=%s, want item response", addResponse.Code, addResponse.Body.String())
	}
	if collectionApp.addRequest.MediaType != "movie" || collectionApp.addRequest.TMDBID != 101 {
		t.Fatalf("add request=%#v, want movie 101", collectionApp.addRequest)
	}

	reorder := httptest.NewRequest(http.MethodPut, "/api/collections/collection-id/items/order", strings.NewReader(`{"itemIds":["item-id"]}`))
	reorder.AddCookie(&http.Cookie{Name: "qt_session", Value: "raw-session-token"})
	reorderResponse := httptest.NewRecorder()
	server.ServeHTTP(reorderResponse, reorder)
	if reorderResponse.Code != http.StatusOK || len(collectionApp.reorderRequest.ItemIDs) != 1 || collectionApp.reorderRequest.ItemIDs[0] != "item-id" {
		t.Fatalf("reorder status=%d request=%#v, want item-id reorder", reorderResponse.Code, collectionApp.reorderRequest)
	}

	remove := httptest.NewRequest(http.MethodDelete, "/api/collections/collection-id/items/item-id", nil)
	remove.AddCookie(&http.Cookie{Name: "qt_session", Value: "raw-session-token"})
	removeResponse := httptest.NewRecorder()
	server.ServeHTTP(removeResponse, remove)
	if removeResponse.Code != http.StatusNoContent || collectionApp.removedItemID != "item-id" {
		t.Fatalf("remove status=%d item=%q, want no content item-id", removeResponse.Code, collectionApp.removedItemID)
	}

	deleteRequest := httptest.NewRequest(http.MethodDelete, "/api/collections/collection-id", nil)
	deleteRequest.AddCookie(&http.Cookie{Name: "qt_session", Value: "raw-session-token"})
	deleteResponse := httptest.NewRecorder()
	server.ServeHTTP(deleteResponse, deleteRequest)
	if deleteResponse.Code != http.StatusNoContent || collectionApp.deletedCollectionID != "collection-id" {
		t.Fatalf("delete status=%d collection=%q, want no content collection-id", deleteResponse.Code, collectionApp.deletedCollectionID)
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
