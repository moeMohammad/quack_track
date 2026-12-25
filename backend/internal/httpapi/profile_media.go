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

func (s *Server) handleProfileMediaUpload(w http.ResponseWriter, r *http.Request, user AuthUser) {
	var request profilemedia.CreateUploadRequest
	if !decodeJSON(w, r, &request) {
		return
	}
	response, err := s.config.ProfileMedia.CreateUpload(r.Context(), user.ID, request)
	writeResult(w, http.StatusOK, response, err)
}

func (s *Server) handleProfileMediaComplete(w http.ResponseWriter, r *http.Request, user AuthUser) {
	var request profilemedia.CompleteUploadRequest
	if !decodeJSON(w, r, &request) {
		return
	}
	response, err := s.config.ProfileMedia.CompleteUpload(r.Context(), user.ID, request)
	writeResult(w, http.StatusOK, response, err)
}
