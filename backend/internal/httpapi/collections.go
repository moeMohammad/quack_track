package httpapi

import (
	"context"
	"net/http"
	"quacktrack/backend/internal/collections"
)

type CollectionApp interface {
	ListUserCollections(context.Context, string, *string) ([]collections.CollectionSummaryResponse, error)
	GetUserCollection(context.Context, string, string, *string) (collections.CollectionDetailResponse, error)
	ListCurrentUserCollections(context.Context, string, string, *int64, string) ([]collections.CollectionSummaryResponse, error)
	CreateCollection(context.Context, string, collections.CreateCollectionRequest) (collections.CollectionSummaryResponse, error)
	UpdateCollection(context.Context, string, string, collections.UpdateCollectionRequest) (collections.CollectionSummaryResponse, error)
	DeleteCollection(context.Context, string, string) error
	AddItem(context.Context, string, string, collections.AddCollectionItemRequest) (collections.CollectionItemResponse, error)
	RemoveItem(context.Context, string, string, string) error
	ReorderItems(context.Context, string, string, collections.ReorderCollectionItemsRequest) (collections.CollectionDetailResponse, error)
}

func (s *Server) handleUserCollections(w http.ResponseWriter, r *http.Request) {
	response, err := s.config.Collections.ListUserCollections(r.Context(), r.PathValue("username"), s.viewerIDOrNil(r))
	writeResult(w, http.StatusOK, response, err)
}

func (s *Server) handleUserCollectionDetail(w http.ResponseWriter, r *http.Request) {
	response, err := s.config.Collections.GetUserCollection(r.Context(), r.PathValue("username"), r.PathValue("slug"), s.viewerIDOrNil(r))
	writeResult(w, http.StatusOK, response, err)
}

func (s *Server) handleCollectionListMine(w http.ResponseWriter, r *http.Request, user AuthUser) {
	response, err := s.config.Collections.ListCurrentUserCollections(
		r.Context(),
		user.ID,
		r.URL.Query().Get("mediaType"),
		queryOptionalInt64(r, "tmdbId"),
		queryString(r, "mediaVariant", "main"),
	)
	writeResult(w, http.StatusOK, response, err)
}

func (s *Server) handleCollectionCreate(w http.ResponseWriter, r *http.Request, user AuthUser) {
	var request collections.CreateCollectionRequest
	if !decodeJSON(w, r, &request) {
		return
	}
	response, err := s.config.Collections.CreateCollection(r.Context(), user.ID, request)
	writeResult(w, http.StatusCreated, response, err)
}

func (s *Server) handleCollectionUpdate(w http.ResponseWriter, r *http.Request, user AuthUser) {
	var request collections.UpdateCollectionRequest
	if !decodeJSON(w, r, &request) {
		return
	}
	response, err := s.config.Collections.UpdateCollection(r.Context(), user.ID, r.PathValue("collectionID"), request)
	writeResult(w, http.StatusOK, response, err)
}

func (s *Server) handleCollectionDelete(w http.ResponseWriter, r *http.Request, user AuthUser) {
	writeNoContent(w, s.config.Collections.DeleteCollection(r.Context(), user.ID, r.PathValue("collectionID")))
}

func (s *Server) handleCollectionAddItem(w http.ResponseWriter, r *http.Request, user AuthUser) {
	var request collections.AddCollectionItemRequest
	if !decodeJSON(w, r, &request) {
		return
	}
	response, err := s.config.Collections.AddItem(r.Context(), user.ID, r.PathValue("collectionID"), request)
	writeResult(w, http.StatusOK, response, err)
}

func (s *Server) handleCollectionRemoveItem(w http.ResponseWriter, r *http.Request, user AuthUser) {
	writeNoContent(w, s.config.Collections.RemoveItem(r.Context(), user.ID, r.PathValue("collectionID"), r.PathValue("itemID")))
}

func (s *Server) handleCollectionReorderItems(w http.ResponseWriter, r *http.Request, user AuthUser) {
	var request collections.ReorderCollectionItemsRequest
	if !decodeJSON(w, r, &request) {
		return
	}
	response, err := s.config.Collections.ReorderItems(r.Context(), user.ID, r.PathValue("collectionID"), request)
	writeResult(w, http.StatusOK, response, err)
}
