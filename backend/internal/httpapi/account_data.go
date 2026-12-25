package httpapi

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"time"

	"quacktrack/backend/internal/calendar"
	"quacktrack/backend/internal/library"
)

const calendarFeedPrefix = "/api/calendar/"

type CalendarApp interface {
	Status(context.Context, string) (calendar.FeedStatus, error)
	CreateLink(context.Context, string) (calendar.FeedLink, error)
	Disable(context.Context, string) error
	Render(context.Context, string) (string, error)
}

func (s *Server) handleExportMe(w http.ResponseWriter, r *http.Request) {
	export, err := s.config.App.ExportMe(r.Context(), s.readSessionCookie(r))
	if err != nil {
		writeError(w, err)
		return
	}
	filename := "quacktrack-export-" + time.Now().UTC().Format(time.DateOnly) + ".json"
	w.Header().Set("Content-Disposition", `attachment; filename="`+filename+`"`)
	writeJSON(w, http.StatusOK, export)
}

func (s *Server) handleLibraryImport(w http.ResponseWriter, r *http.Request, user AuthUser) {
	var request library.ImportRequest
	if !decodeJSON(w, r, &request) {
		return
	}
	response, err := s.config.Library.ImportBatch(r.Context(), user.ID, request)
	writeResult(w, http.StatusOK, response, err)
}

func (s *Server) handleCalendarFeedStatus(w http.ResponseWriter, r *http.Request, user AuthUser) {
	status, err := s.config.Calendar.Status(r.Context(), user.ID)
	writeResult(w, http.StatusOK, status, err)
}

func (s *Server) handleCalendarFeedCreate(w http.ResponseWriter, r *http.Request, user AuthUser) {
	link, err := s.config.Calendar.CreateLink(r.Context(), user.ID)
	writeResult(w, http.StatusOK, link, err)
}

func (s *Server) handleCalendarFeedDisable(w http.ResponseWriter, r *http.Request, user AuthUser) {
	writeNoContent(w, s.config.Calendar.Disable(r.Context(), user.ID))
}

// handleCalendarFeed is public because calendar apps can't log in. The token in
// the URL is the credential, and any failure looks the same so a guessed token
// reveals nothing.
func (s *Server) handleCalendarFeed(w http.ResponseWriter, r *http.Request) {
	token, ok := strings.CutSuffix(r.PathValue("file"), ".ics")
	if !ok || token == "" {
		writeError(w, NewHTTPError(http.StatusNotFound, "Calendar feed not found"))
		return
	}
	body, err := s.config.Calendar.Render(r.Context(), token)
	if errors.Is(err, calendar.ErrFeedNotFound) {
		writeError(w, NewHTTPError(http.StatusNotFound, "Calendar feed not found"))
		return
	}
	if err != nil {
		writeError(w, err)
		return
	}
	w.Header().Set("Content-Type", "text/calendar; charset=utf-8")
	w.Header().Set("Cache-Control", "private, max-age=3600")
	w.Header().Del("Pragma")
	w.Header().Del("Expires")
	writeWithETag(w, r, []byte(body))
}
