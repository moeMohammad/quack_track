package httpapi

import (
	"context"
	"net/http"
	"quacktrack/backend/internal/profilemedia"
)

type ProfileMediaApp interface {
	CreateUpload(context.Context, string, profilemedia.CreateUploadRequest) (profilemedia.UploadResponse, error)
	CompleteUpload(context.Context, string, profilemedia.CompleteUploadRequest) (profilemedia.User, error)
}

func (s *Server) handleProfileMediaUpload(w http.ResponseWriter, r *http.Request) {
	user, ok := s.requireAuthenticatedUser(w, r)
	if !ok {
		return
	}
	var request profilemedia.CreateUploadRequest
	if !decodeJSON(w, r, &request) {
		return
	}
	response, err := s.requireProfileMedia().CreateUpload(r.Context(), user.ID, request)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, response)
}

func (s *Server) handleProfileMediaComplete(w http.ResponseWriter, r *http.Request) {
	user, ok := s.requireAuthenticatedUser(w, r)
	if !ok {
		return
	}
	var request profilemedia.CompleteUploadRequest
	if !decodeJSON(w, r, &request) {
		return
	}
	response, err := s.requireProfileMedia().CompleteUpload(r.Context(), user.ID, request)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, response)
}
