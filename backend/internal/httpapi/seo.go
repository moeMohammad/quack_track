package httpapi

import (
	"context"
	"net/http"
	"quacktrack/backend/internal/seo"
	"strconv"
	"strings"
)

type SEOApp interface {
	CacheSeconds() int64
	RobotsTxt() string
	SitemapIndex(context.Context) (string, error)
	PagesSitemap() (string, error)
	MediaSitemap(context.Context, string, int) (string, error)
	UserSitemap(context.Context, int) (string, error)
	ReviewSitemap(context.Context, int) (string, error)
	RenderForPath(context.Context, string) (seo.RenderResponse, error)
}

func (s *Server) handleSEORender(w http.ResponseWriter, r *http.Request) {
	response, err := s.requireSEO().RenderForPath(r.Context(), r.URL.Query().Get("path"))
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, response)
}

func (s *Server) handleRobotsTxt(w http.ResponseWriter, _ *http.Request) {
	s.writeCachedText(w, "text/plain; charset=utf-8", s.requireSEO().RobotsTxt())
}

func (s *Server) handleSitemapIndex(w http.ResponseWriter, r *http.Request) {
	body, err := s.requireSEO().SitemapIndex(r.Context())
	if err != nil {
		writeError(w, err)
		return
	}
	s.writeCachedText(w, "application/xml; charset=utf-8", body)
}

func (s *Server) handleSEOFile(w http.ResponseWriter, r *http.Request) {
	file := r.PathValue("seoFile")
	switch {
	case file == "sitemap_pages.xml":
		body, err := s.requireSEO().PagesSitemap()
		if err != nil {
			writeError(w, err)
			return
		}
		s.writeCachedText(w, "application/xml; charset=utf-8", body)
	case strings.HasPrefix(file, "sitemap_movies_") && strings.HasSuffix(file, ".xml"):
		s.handleMediaSitemapFile(w, r, "movie", file, "sitemap_movies_")
	case strings.HasPrefix(file, "sitemap_tv_") && strings.HasSuffix(file, ".xml"):
		s.handleMediaSitemapFile(w, r, "tv", file, "sitemap_tv_")
	case strings.HasPrefix(file, "sitemap_users_") && strings.HasSuffix(file, ".xml"):
		page := sitemapPageFromFile(file, "sitemap_users_")
		body, err := s.requireSEO().UserSitemap(r.Context(), page)
		if err != nil {
			writeError(w, err)
			return
		}
		s.writeCachedText(w, "application/xml; charset=utf-8", body)
	case strings.HasPrefix(file, "sitemap_reviews_") && strings.HasSuffix(file, ".xml"):
		body, err := s.requireSEO().ReviewSitemap(r.Context(), sitemapPageFromFile(file, "sitemap_reviews_"))
		if err != nil {
			writeError(w, err)
			return
		}
		s.writeCachedText(w, "application/xml; charset=utf-8", body)
	default:
		http.NotFound(w, r)
	}
}

func (s *Server) handleMovieSitemap(w http.ResponseWriter, r *http.Request) {
	s.handleMediaSitemap(w, r, "movie")
}

func (s *Server) handleTVSitemap(w http.ResponseWriter, r *http.Request) {
	s.handleMediaSitemap(w, r, "tv")
}

func (s *Server) handleMediaSitemap(w http.ResponseWriter, r *http.Request, mediaType string) {
	body, err := s.requireSEO().MediaSitemap(r.Context(), mediaType, pathIntValue(r, "page"))
	if err != nil {
		writeError(w, err)
		return
	}
	s.writeCachedText(w, "application/xml; charset=utf-8", body)
}

func (s *Server) handleMediaSitemapFile(w http.ResponseWriter, r *http.Request, mediaType string, file string, prefix string) {
	body, err := s.requireSEO().MediaSitemap(r.Context(), mediaType, sitemapPageFromFile(file, prefix))
	if err != nil {
		writeError(w, err)
		return
	}
	s.writeCachedText(w, "application/xml; charset=utf-8", body)
}

func (s *Server) handleUserSitemap(w http.ResponseWriter, r *http.Request) {
	body, err := s.requireSEO().UserSitemap(r.Context(), pathIntValue(r, "page"))
	if err != nil {
		writeError(w, err)
		return
	}
	s.writeCachedText(w, "application/xml; charset=utf-8", body)
}

func sitemapPageFromFile(file string, prefix string) int {
	pagePart := strings.TrimSuffix(strings.TrimPrefix(file, prefix), ".xml")
	page, _ := strconv.Atoi(pagePart)
	return page
}

func (s *Server) writeCachedText(w http.ResponseWriter, contentType string, body string) {
	w.Header().Set("Content-Type", contentType)
	w.Header().Set("Cache-Control", "public, max-age="+strconv.FormatInt(s.requireSEO().CacheSeconds(), 10))
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write([]byte(body))
}
