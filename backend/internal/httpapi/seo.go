package httpapi

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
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
	CollectionSitemap(context.Context, int) (string, error)
	RenderForPath(context.Context, string) (seo.RenderResponse, error)
}

func (s *Server) handleSEORender(w http.ResponseWriter, r *http.Request) {
	response, err := s.config.SEO.RenderForPath(r.Context(), r.URL.Query().Get("path"))
	if err != nil {
		writeError(w, err)
		return
	}
	payload, err := json.Marshal(response)
	if err != nil {
		writeError(w, err)
		return
	}
	w.Header().Del("Expires")
	s.writeCachedText(w, r, "application/json; charset=utf-8", string(payload))
}

func (s *Server) handleRobotsTxt(w http.ResponseWriter, r *http.Request) {
	s.writeCachedText(w, r, "text/plain; charset=utf-8", s.config.SEO.RobotsTxt())
}

func (s *Server) handleSitemapIndex(w http.ResponseWriter, r *http.Request) {
	body, err := s.config.SEO.SitemapIndex(r.Context())
	s.writeSitemap(w, r, body, err)
}

func (s *Server) handleSEOFile(w http.ResponseWriter, r *http.Request) {
	file := r.PathValue("seoFile")
	var body string
	var err error
	switch {
	case file == "sitemap.xml":
		body, err = s.config.SEO.SitemapIndex(r.Context())
	case file == "sitemap_pages.xml":
		body, err = s.config.SEO.PagesSitemap()
	case strings.HasPrefix(file, "sitemap_movies_") && strings.HasSuffix(file, ".xml"):
		body, err = s.config.SEO.MediaSitemap(r.Context(), "movie", sitemapPageFromFile(file, "sitemap_movies_"))
	case strings.HasPrefix(file, "sitemap_tv_") && strings.HasSuffix(file, ".xml"):
		body, err = s.config.SEO.MediaSitemap(r.Context(), "tv", sitemapPageFromFile(file, "sitemap_tv_"))
	case strings.HasPrefix(file, "sitemap_users_") && strings.HasSuffix(file, ".xml"):
		body, err = s.config.SEO.UserSitemap(r.Context(), sitemapPageFromFile(file, "sitemap_users_"))
	case strings.HasPrefix(file, "sitemap_reviews_") && strings.HasSuffix(file, ".xml"):
		body, err = s.config.SEO.ReviewSitemap(r.Context(), sitemapPageFromFile(file, "sitemap_reviews_"))
	case strings.HasPrefix(file, "sitemap_collections_") && strings.HasSuffix(file, ".xml"):
		body, err = s.config.SEO.CollectionSitemap(r.Context(), sitemapPageFromFile(file, "sitemap_collections_"))
	default:
		http.NotFound(w, r)
		return
	}
	s.writeSitemap(w, r, body, err)
}

func (s *Server) writeSitemap(w http.ResponseWriter, r *http.Request, body string, err error) {
	if err != nil {
		writeError(w, err)
		return
	}
	s.writeCachedText(w, r, "application/xml; charset=utf-8", body)
}

func sitemapPageFromFile(file string, prefix string) int {
	pagePart := strings.TrimSuffix(strings.TrimPrefix(file, prefix), ".xml")
	page, _ := strconv.Atoi(pagePart)
	return page
}

func (s *Server) writeCachedText(w http.ResponseWriter, r *http.Request, contentType string, body string) {
	cacheSeconds := s.config.SEO.CacheSeconds()
	w.Header().Set("Content-Type", contentType)
	w.Header().Set("Cache-Control", "public, max-age=300, s-maxage="+strconv.FormatInt(cacheSeconds, 10)+", stale-while-revalidate=86400")
	addVaryHeader(w, "Accept-Encoding")
	writeWithETag(w, r, []byte(body))
}

func writeWithETag(w http.ResponseWriter, r *http.Request, body []byte) {
	etag := computeETag(body)
	w.Header().Set("ETag", etag)
	if etagMatches(r.Header.Get("If-None-Match"), etag) {
		w.WriteHeader(http.StatusNotModified)
		return
	}
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(body)
}

func computeETag(body []byte) string {
	sum := sha256.Sum256(body)
	return `"` + hex.EncodeToString(sum[:16]) + `"`
}

func etagMatches(header string, etag string) bool {
	if header == "" {
		return false
	}
	for _, part := range strings.Split(header, ",") {
		candidate := strings.TrimSpace(part)
		if candidate == "*" || candidate == etag || strings.TrimPrefix(candidate, "W/") == etag {
			return true
		}
	}
	return false
}
