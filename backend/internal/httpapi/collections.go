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
	response, err := s.requireCollections().ListUserCollections(r.Context(), r.PathValue("username"), s.viewerIDOrNil(r))
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, response)
}

func (s *Server) handleUserCollectionDetail(w http.ResponseWriter, r *http.Request) {
	response, err := s.requireCollections().GetUserCollection(r.Context(), r.PathValue("username"), r.PathValue("slug"), s.viewerIDOrNil(r))
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, response)
}

func (s *Server) handleCollectionListMine(w http.ResponseWriter, r *http.Request) {
	user, ok := s.requireAuthenticatedUser(w, r)
	if !ok {
		return
	}
	response, err := s.requireCollections().ListCurrentUserCollections(
		r.Context(),
		user.ID,
		r.URL.Query().Get("mediaType"),
		queryOptionalInt64(r, "tmdbId"),
		queryString(r, "mediaVariant", "main"),
	)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, response)
}

func (s *Server) handleCollectionCreate(w http.ResponseWriter, r *http.Request) {
	user, ok := s.requireAuthenticatedUser(w, r)
	if !ok {
		return
	}
	var request collections.CreateCollectionRequest
	if !decodeJSON(w, r, &request) {
		return
	}
	response, err := s.requireCollections().CreateCollection(r.Context(), user.ID, request)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, response)
}

func (s *Server) handleCollectionUpdate(w http.ResponseWriter, r *http.Request) {
	user, ok := s.requireAuthenticatedUser(w, r)
	if !ok {
		return
	}
	var request collections.UpdateCollectionRequest
	if !decodeJSON(w, r, &request) {
		return
	}
	response, err := s.requireCollections().UpdateCollection(r.Context(), user.ID, r.PathValue("collectionID"), request)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, response)
}

func (s *Server) handleCollectionDelete(w http.ResponseWriter, r *http.Request) {
	user, ok := s.requireAuthenticatedUser(w, r)
	if !ok {
		return
	}
	if err := s.requireCollections().DeleteCollection(r.Context(), user.ID, r.PathValue("collectionID")); err != nil {
		writeError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) handleCollectionAddItem(w http.ResponseWriter, r *http.Request) {
	user, ok := s.requireAuthenticatedUser(w, r)
	if !ok {
		return
	}
	var request collections.AddCollectionItemRequest
	if !decodeJSON(w, r, &request) {
		return
	}
	response, err := s.requireCollections().AddItem(r.Context(), user.ID, r.PathValue("collectionID"), request)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, response)
}

func (s *Server) handleCollectionRemoveItem(w http.ResponseWriter, r *http.Request) {
	user, ok := s.requireAuthenticatedUser(w, r)
	if !ok {
		return
	}
	if err := s.requireCollections().RemoveItem(r.Context(), user.ID, r.PathValue("collectionID"), r.PathValue("itemID")); err != nil {
		writeError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) handleCollectionReorderItems(w http.ResponseWriter, r *http.Request) {
	user, ok := s.requireAuthenticatedUser(w, r)
	if !ok {
		return
	}
	var request collections.ReorderCollectionItemsRequest
	if !decodeJSON(w, r, &request) {
		return
	}
	response, err := s.requireCollections().ReorderItems(r.Context(), user.ID, r.PathValue("collectionID"), request)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, response)
}
