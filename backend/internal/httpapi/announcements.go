package httpapi

import (
	"context"
	"net/http"
	"quacktrack/backend/internal/announcements"
)

type AnnouncementApp interface {
	Active(context.Context, string) ([]announcements.Response, error)
	ListAll(context.Context) ([]announcements.Response, error)
	Create(context.Context, string, announcements.Request) (announcements.Response, error)
	Update(context.Context, string, string, announcements.Request) (announcements.Response, error)
	Publish(context.Context, string, string) (announcements.Response, error)
	Unpublish(context.Context, string, string) (announcements.Response, error)
}

func (s *Server) handleAnnouncementActive(w http.ResponseWriter, r *http.Request) {
	response, err := s.config.Announcements.Active(r.Context(), r.URL.Query().Get("placement"))
	writeResult(w, http.StatusOK, response, err)
}

func (s *Server) handleAdminAnnouncementList(w http.ResponseWriter, r *http.Request, _ AuthUser) {
	response, err := s.config.Announcements.ListAll(r.Context())
	writeResult(w, http.StatusOK, response, err)
}

func (s *Server) handleAdminAnnouncementCreate(w http.ResponseWriter, r *http.Request, user AuthUser) {
	var request announcements.Request
	if !decodeJSON(w, r, &request) {
		return
	}
	response, err := s.config.Announcements.Create(r.Context(), user.ID, request)
	writeResult(w, http.StatusCreated, response, err)
}

func (s *Server) handleAdminAnnouncementUpdate(w http.ResponseWriter, r *http.Request, user AuthUser) {
	var request announcements.Request
	if !decodeJSON(w, r, &request) {
		return
	}
	response, err := s.config.Announcements.Update(r.Context(), user.ID, r.PathValue("announcementID"), request)
	writeResult(w, http.StatusOK, response, err)
}

func (s *Server) handleAdminAnnouncementPublish(w http.ResponseWriter, r *http.Request, user AuthUser) {
	response, err := s.config.Announcements.Publish(r.Context(), user.ID, r.PathValue("announcementID"))
	writeResult(w, http.StatusOK, response, err)
}

func (s *Server) handleAdminAnnouncementUnpublish(w http.ResponseWriter, r *http.Request, user AuthUser) {
	response, err := s.config.Announcements.Unpublish(r.Context(), user.ID, r.PathValue("announcementID"))
	writeResult(w, http.StatusOK, response, err)
}
